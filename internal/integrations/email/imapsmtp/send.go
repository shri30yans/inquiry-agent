package imapsmtp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/mail"
	"path"
	"strings"
	"time"

	"github.com/jhillyerd/enmime"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// Send implements email.Sender.
//
// Nothing is persisted here, including no copy into the Sent folder: the caller
// owns storage and reconciliation, and an adapter that silently appended to a
// mailbox would create a second record of a send that the platform cannot
// correlate with the workflow that asked for it.
//
// The delivery answer comes from classifySubmission, which reads how far the SMTP
// exchange actually got. That distinction matters more than it looks: once the
// body and the terminating dot have left this process, a dropped connection means
// the relay may have queued the message, and a blind retry emails the customer
// twice.
func (a *Adapter) Send(ctx context.Context, acct email.Account, creds email.Credentials, msg email.OutboundMessage) (email.SendResult, error) {
	var result email.SendResult

	settings, err := resolveSettings(acct)
	if err != nil {
		return result, err
	}
	if err := requireSMTPHost(settings); err != nil {
		return result, err
	}
	if err := smtpProfile.requireCredential(creds); err != nil {
		return result, err
	}

	messageID, body, err := a.serialize(acct, msg)
	if err != nil {
		// Nothing left this process, so there is no delivery to reconcile.
		return result, err
	}
	result.ProviderMessageID = messageID

	conn, err := a.dial.dialSMTP(ctx, acct, settings, creds, a.deps.Limits)
	if err != nil {
		// No server ever received the message, so this is the same decision the
		// transport makes when it never connects: report it through
		// classifySubmission rather than leaving the zero value, which would tell
		// the caller to go reconcile a send that never happened.
		return classifySubmission(submissionOutcome{Stage: stageNotConnected, Err: err, Detail: errorDetail(err)}, messageID), err
	}
	defer func() { _ = conn.close() }()

	outcome := conn.submit(submissionRequest{
		From: acct.Address,
		To:   envelopeRecipients(msg),
		Size: int64(len(body)),
		Body: body,
	})
	result = classifySubmission(outcome, messageID)

	a.log(ctx, submissionLevel(result.State), "email send",
		slog.String("account_id", acct.ID),
		slog.String("state", result.State.String()),
		slog.Int("provider_code", result.ProviderCode),
		slog.Int("bytes", len(body)),
	)
	if result.State == email.SendStateUnknown {
		return result, fmt.Errorf("%w: %s", email.ErrDeliveryUnknown, result.Detail)
	}
	return result, nil
}

// serialize builds the complete RFC 5322 message, headers included.
//
// enmime chooses the MIME container structure and the transfer encoding per
// part, which is why the SMTP path does not need to negotiate 8BITMIME: every
// body it emits is ASCII-safe on the wire.
func (a *Adapter) serialize(acct email.Account, msg email.OutboundMessage) (string, []byte, error) {
	from, err := address(smtpAddress{Address: acct.Address, DisplayName: displayName(acct.DisplayName, msg.FromName)})
	if err != nil {
		return "", nil, fmt.Errorf("imapsmtp: account %s sender: %w", acct.ID, err)
	}
	if len(msg.To) == 0 {
		return "", nil, errors.New("imapsmtp: an outbound message needs at least one To recipient")
	}
	to, err := addresses(msg.To)
	if err != nil {
		return "", nil, fmt.Errorf("imapsmtp: To: %w", err)
	}
	cc, err := addresses(msg.Cc)
	if err != nil {
		return "", nil, fmt.Errorf("imapsmtp: Cc: %w", err)
	}
	bcc, err := addresses(msg.Bcc)
	if err != nil {
		return "", nil, fmt.Errorf("imapsmtp: Bcc: %w", err)
	}

	now := a.deps.Clock.Now()
	messageID := a.newMessageID(from.Address, now)
	if msg.InternetMessageID != "" {
		id := normalizeMessageID(msg.InternetMessageID)
		if id == "" || !strings.Contains(id, "@") {
			return "", nil, errors.New("imapsmtp: invalid reserved InternetMessageID")
		}
		messageID = "<" + id + ">"
	}

	b := enmime.Builder().
		From(from.Name, from.Address).
		ToAddrs(to).
		Subject(msg.Subject).
		Date(now).
		Header("Message-ID", messageID)
	if len(cc) > 0 {
		b = b.CCAddrs(cc)
	}
	// Bcc addresses reach the SMTP envelope only: Build writes headers for From,
	// To, Cc and Reply-To but never a Bcc line, so a hidden recipient cannot leak
	// into the stored message or the other recipients' view of it.
	if len(bcc) > 0 {
		b = b.BCCAddrs(bcc)
	}
	if msg.ReplyTo != nil && msg.ReplyTo.Address != "" {
		rt, err := address(smtpAddress{Address: msg.ReplyTo.Address, DisplayName: msg.ReplyTo.DisplayName})
		if err != nil {
			return "", nil, fmt.Errorf("imapsmtp: Reply-To: %w", err)
		}
		b = b.ReplyTo(rt.Name, rt.Address)
	}
	if msg.TextBody != "" {
		b = b.Text([]byte(msg.TextBody))
	}
	if msg.HTMLBody != "" {
		b = b.HTML([]byte(msg.HTMLBody))
	}
	if id := normalizeMessageID(msg.InReplyTo); id != "" {
		b = b.Header("In-Reply-To", inReplyToHeaderValue(id))
		if refs := referencesHeaderValue(buildReferences(msg.References, id)); refs != "" {
			b = b.Header("References", refs)
		}
	} else if refs := referencesHeaderValue(trimReferences(msg.References)); refs != "" {
		b = b.Header("References", refs)
	}
	if msg.ListIDsForThreading != "" {
		b = b.Header("List-Id", msg.ListIDsForThreading)
	}

	attachments, err := a.attachmentParts(context.Background(), msg)
	if err != nil {
		return "", nil, err
	}
	for _, att := range attachments {
		if att.inline {
			b = b.AddInline(att.content, att.contentType, att.filename, att.contentID)
			continue
		}
		b = b.AddAttachment(att.content, att.contentType, att.filename)
	}

	root, err := b.Build()
	if err != nil {
		return "", nil, fmt.Errorf("imapsmtp: build message: %w", err)
	}
	var buf bytes.Buffer
	if err := root.Encode(&buf); err != nil {
		return "", nil, fmt.Errorf("imapsmtp: encode message: %w", err)
	}
	if int64(buf.Len()) > a.deps.Limits.MaxSendBytes {
		return "", nil, fmt.Errorf("imapsmtp: message is %d bytes, over the %d byte send limit; put large files in storage and send a link",
			buf.Len(), a.deps.Limits.MaxSendBytes)
	}
	return messageID, buf.Bytes(), nil
}

// newMessageID mints the Message-ID for one send. A UUID v7 is the local part
// because an identifier derived from the address alone would repeat on every
// reply from this mailbox, which breaks threading and any dedupe keyed on it.
func (a *Adapter) newMessageID(from string, now time.Time) string {
	return "<" + generateMessageID(ids.New(), domainPart(from), now) + ">"
}

// preparedAttachment is one attachment after its bytes have been read and
// bounded.
type preparedAttachment struct {
	filename    string
	contentType string
	contentID   string
	content     []byte
	inline      bool
}

// attachmentParts reads the caller's attachment sources, enforcing the size and
// count ceilings from the reader rather than trusting an advertised size.
func (a *Adapter) attachmentParts(ctx context.Context, msg email.OutboundMessage) ([]preparedAttachment, error) {
	if msg.AttachmentReader == nil {
		return nil, nil
	}
	sources, err := msg.AttachmentReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("imapsmtp: attachments: %w", err)
	}
	if len(sources) > a.deps.Limits.MaxAttachments {
		return nil, fmt.Errorf("imapsmtp: %d attachments over the %d limit", len(sources), a.deps.Limits.MaxAttachments)
	}
	out := make([]preparedAttachment, 0, len(sources))
	for _, src := range sources {
		att, err := a.readAttachment(ctx, src)
		if err != nil {
			return nil, err
		}
		out = append(out, att)
	}
	return out, nil
}

// readAttachment streams one attachment. Open is called again by a retry, so a
// one-shot reader would send an empty part on the second attempt.
func (a *Adapter) readAttachment(ctx context.Context, src email.AttachmentSource) (preparedAttachment, error) {
	if ctx.Err() != nil {
		return preparedAttachment{}, ctx.Err()
	}
	if src.Open == nil {
		return preparedAttachment{}, fmt.Errorf("imapsmtp: attachment %q has no reader", src.Filename)
	}
	rc, err := src.Open()
	if err != nil {
		return preparedAttachment{}, fmt.Errorf("imapsmtp: open attachment %q: %w", src.Filename, err)
	}
	defer func() { _ = rc.Close() }()

	ceiling := a.deps.Limits.MaxAttachmentBytes
	content, err := io.ReadAll(io.LimitReader(rc, ceiling+1))
	if err != nil {
		return preparedAttachment{}, fmt.Errorf("imapsmtp: read attachment %q: %w", src.Filename, err)
	}
	if int64(len(content)) > ceiling {
		return preparedAttachment{}, fmt.Errorf("imapsmtp: attachment %q is over the %d byte limit", src.Filename, ceiling)
	}
	contentType := src.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return preparedAttachment{
		filename:    cleanFilename(src.Filename, contentType),
		contentType: contentType,
		contentID:   src.ContentID,
		content:     content,
		// An inline part without a Content-ID cannot be referenced by the HTML
		// body, so it is delivered as a normal attachment instead.
		inline: src.Inline && src.ContentID != "",
	}, nil
}

// classifySubmission decides what the provider actually confirmed.
func classifySubmission(o submissionOutcome, messageID string) email.SendResult {
	res := email.SendResult{
		ProviderMessageID: messageID,
		ProviderCode:      o.Code,
		Detail:            o.Detail,
	}
	switch o.Stage {
	case stageReplyReceived:
		if o.Code >= 200 && o.Code < 300 {
			res.State = email.SendStateAcceptedByProvider
		} else {
			res.State = email.SendStateRejected
		}
	case stageMailRejected, stageRcptRejected:
		// The refusal came before any body byte was offered, so the message
		// definitely was not accepted.
		res.State = email.SendStateRejected
	case stageDataGranted, stageBodyTransferred:
		// The transaction was open. Whether the relay queued the message is
		// unknowable from this side, which is exactly what SendStateUnknown is
		// for: the caller must reconcile, not retry.
		res.State = email.SendStateUnknown
		res.ProviderCode = 0
		if res.Detail == "" {
			res.Detail = errorDetail(o.Err)
		}
	default:
		// stageNotConnected: no server ever received the message, so a retry is
		// safe and there is nothing to reconcile.
		res.State = email.SendStateRejected
		if res.Detail == "" {
			res.Detail = errorDetail(o.Err)
		}
	}
	return res
}

// submissionLevel keeps a successful send quiet and raises anything an operator
// should look at.
func submissionLevel(s email.SendState) slog.Level {
	switch s {
	case email.SendStateAcceptedByProvider:
		return slog.LevelDebug
	case email.SendStateRejected:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// envelopeRecipients is the RCPT TO list: everyone the relay must deliver to,
// which is To plus Cc plus Bcc. The Bcc addresses appear here and nowhere in the
// headers.
func envelopeRecipients(msg email.OutboundMessage) []string {
	all := make([]string, 0, len(msg.To)+len(msg.Cc)+len(msg.Bcc))
	for _, group := range [][]email.Mailbox{msg.To, msg.Cc, msg.Bcc} {
		for _, m := range group {
			if addr := strings.TrimSpace(m.Address); addr != "" {
				all = append(all, addr)
			}
		}
	}
	return all
}

// addresses parses a whole recipient group.
func addresses(in []email.Mailbox) ([]mail.Address, error) {
	out := make([]mail.Address, 0, len(in))
	for _, m := range in {
		a, err := address(smtpAddress{Address: m.Address, DisplayName: m.DisplayName})
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// smtpAddress is one participant of a message, before parsing.
type smtpAddress struct {
	Address     string
	DisplayName string
}

// address parses one address and re-attaches its display name. Parsing rather
// than string concatenation is what makes a stored address containing a CR or LF
// an error instead of a header-injection vector.
func address(s smtpAddress) (mail.Address, error) {
	addr := strings.TrimSpace(s.Address)
	if addr == "" {
		return mail.Address{}, errors.New("imapsmtp: an address is empty")
	}
	parsed, err := mail.ParseAddress(addr)
	if err != nil {
		return mail.Address{}, fmt.Errorf("imapsmtp: address %q is not a valid RFC 5322 address", addr)
	}
	parsed.Name = s.DisplayName
	return *parsed, nil
}

// displayName prefers the per-message override, then the account's.
func displayName(acct, override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	return acct
}

// cleanFilename removes path separators and characters that could break out of a
// quoted filename: a stored filename becomes a header value.
func cleanFilename(name, contentType string) string {
	out := path.Base(strings.ReplaceAll(name, "\\", "/"))
	if out == "." || out == "/" {
		out = ""
	}
	var b strings.Builder
	for _, r := range out {
		if r == 0 || r == '\n' || r == '\r' || r == '"' {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return fallbackFilename(contentType)
	}
	if len(cleaned) > 200 {
		return cleaned[:200]
	}
	return cleaned
}

// fallbackFilename names an unnamed part by its type so a recipient's client can
// still save it.
func fallbackFilename(contentType string) string {
	exts, err := mime.ExtensionsByType(contentType)
	if err == nil && len(exts) > 0 {
		return "attachment" + exts[len(exts)-1]
	}
	return "attachment"
}

// domainPart is the Message-ID host: the address's domain keeps generated IDs
// inside the tenant's own DNS space.
func domainPart(address string) string {
	if i := strings.IndexByte(address, '@'); i >= 0 {
		return address[i+1:]
	}
	return ""
}
