package imapsmtp

import (
	"bytes"
	"fmt"
	"io"
	"net/mail"
	"net/textproto"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jhillyerd/enmime"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// messageRef identifies one message the way this adapter identifies it to the
// persistence layer. UIDValidity is part of it because an IMAP UID is only
// meaningful inside one UID namespace: after a folder is recreated, UID 7 is a
// different message, and a key that ignores that would either collide or
// silently drop mail.
type messageRef struct {
	Mailbox     string
	UIDValidity uint32
	UID         uint32
}

// providerMessageID renders the stable provider-side identifier.
func providerMessageID(ref messageRef) string {
	return fmt.Sprintf("imap:%s:%d:%d", ref.Mailbox, ref.UIDValidity, ref.UID)
}

// maxParseNotes bounds how many parse problems are described in one note. A
// catastrophically broken message can generate hundreds of warnings, and the
// note is stored in a database column, not streamed to a console.
const maxParseNotes = 6

// maxHeaderEntries bounds the preserved header map so a spam message with two
// hundred Received lines cannot dominate storage.
const maxHeaderEntries = 64

// maxHeaderValueLen bounds one preserved header value.
const maxHeaderValueLen = 512

// messageParser is the enmime parser used for every message.
//
// The default configuration is deliberate rather than a shortcut. In particular
// character detection stays enabled, because enmime only falls back to guessing
// when the declared charset is unusable, and RFC 2047 encoded words plus charset
// conversion are handled inside ReadEnvelope. What the synchronization loop needs
// is the behaviour that keeps damaged parts as recorded errors instead of
// failures, which is what parseMessage implements around this parser.
var messageParser = enmime.NewParser()

// parseMessage turns one fetched message into the provider-neutral
// InboundMessage the persistence layer stores.
//
// It does not return an error. A malformed message produces a usable value with
// ParseNote explaining what is missing; the alternative, aborting the run, means
// one broken customer reply blocks every other mailbox message behind it.
func (a *Adapter) parseMessage(f fetchedMessage, ref messageRef) email.InboundMessage {
	limits := a.deps.Limits
	msg := email.InboundMessage{
		ProviderMessageID: providerMessageID(ref),
		ReceivedAt:        f.InternalDate,
		Headers:           map[string]string{},
	}
	var notes []string

	// BodyTruncated is reported from the fetch, not from the parse: the server
	// had more bytes than we were allowed to take, and that fact survives even
	// when the truncated bytes turn out to be unparseable.
	if f.Truncated {
		msg.BodyTruncated = true
		msg.TruncatedAt = len(f.Body)
		notes = append(notes, fmt.Sprintf("body capped at %d of %d bytes by policy", len(f.Body), f.Size))
	}

	if len(f.Body) == 0 {
		notes = append(notes, "message body was empty; envelope fields only")
		applyEnvelope(&msg, f.Envelope)
		msg.ParseNote = joinNotes(notes)
		return msg
	}

	env, err := messageParser.ReadEnvelope(bytes.NewReader(f.Body))
	if err != nil {
		// enmime could not build a part tree at all. Fall back to the server's
		// ENVELOPE so the message is still visible, addressable and threadable.
		notes = append(notes, "MIME parse failed: "+truncateOneLine(err.Error(), 200))
		applyEnvelope(&msg, f.Envelope)
		msg.ParseNote = joinNotes(notes)
		return msg
	}

	// Headers first: they are what threading and deduplication depend on, and
	// they are readable even when the body is a disaster.
	preserveHeaders(&msg, env)

	msg.Subject = env.GetHeader("Subject")
	msg.TextBody = env.Text
	msg.HTMLBody = env.HTML

	if id := normalizeMessageID(msg.Headers["Message-Id"]); id != "" {
		msg.InternetMessageID = id
	} else if f.Envelope != nil && f.Envelope.MessageID != "" {
		msg.InternetMessageID = normalizeMessageID(f.Envelope.MessageID)
	}
	msg.InReplyTo = firstMessageID(msg.Headers["In-Reply-To"])
	msg.References = messageIDList(msg.Headers["References"])

	applyAddresses(&msg, env, f.Envelope, &notes)
	applyDate(&msg, env, f.Envelope, f.InternalDate, &notes)
	applyBodies(&msg, env, f, &notes)
	applyAttachments(&msg, env, limits, &notes)
	applyParseErrors(env, &notes)

	msg.ParseNote = joinNotes(notes)
	return msg
}

// preserveHeaders copies the envelope header set into the message. Keys are
// stored in Go's canonical form so a lookup cannot miss because a server wrote
// "message-id".
func preserveHeaders(msg *email.InboundMessage, env *enmime.Envelope) {
	keys := env.GetHeaderKeys()
	sort.Strings(keys)
	added := 0
	for _, k := range keys {
		if added >= maxHeaderEntries {
			return
		}
		v := env.GetHeader(k)
		if v == "" {
			continue
		}
		msg.Headers[mailCanonical(k)] = truncateOneLine(v, maxHeaderValueLen)
		added++
	}
}

// mailCanonical normalizes a header key for storage and lookup.
//
// textproto's rule is the one net/mail and enmime both apply, so callers can
// lowercase-and-lookup with the same function they would use on a net/mail
// Message. Note the resulting spelling is "Message-Id", not "Message-ID".
func mailCanonical(k string) string {
	return textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(k))
}

// applyAddresses fills From, To and Cc, preferring the parsed headers and
// falling back to the server envelope when a header is unparsable.
func applyAddresses(msg *email.InboundMessage, env *enmime.Envelope, fallback *envelopeData, notes *[]string) {
	from, err := env.AddressList("From")
	if mboxes := toMailbox(from); len(mboxes) > 0 {
		msg.From = mboxes[0]
	} else {
		// Either the header did not parse or it held no usable address. Both
		// are common in spam and in messages from broken mailing lists.
		if err != nil {
			*notes = append(*notes, "From header unparsable: "+truncateOneLine(err.Error(), 120))
		}
		if fallback != nil && len(fallback.From) > 0 {
			msg.From = fallback.From[0]
			msg.To = fallback.To
			msg.Cc = fallback.Cc
			*notes = append(*notes, "address headers were unusable; server envelope used instead")
			return
		}
	}

	if to, err := env.AddressList("To"); err == nil && len(to) > 0 {
		msg.To = toMailbox(to)
	} else if len(msg.To) == 0 && fallback != nil && len(fallback.To) > 0 {
		msg.To = fallback.To
	}
	if cc, err := env.AddressList("Cc"); err == nil && len(cc) > 0 {
		msg.Cc = toMailbox(cc)
	} else if len(msg.Cc) == 0 && fallback != nil && len(fallback.Cc) > 0 {
		msg.Cc = fallback.Cc
	}
}

// toMailbox converts net/mail addresses into the contract's Mailbox type.
func toMailbox(in []*mail.Address) []email.Mailbox {
	out := make([]email.Mailbox, 0, len(in))
	for _, a := range in {
		if a == nil {
			continue
		}
		out = append(out, email.Mailbox{Address: strings.TrimSpace(a.Address), DisplayName: strings.TrimSpace(a.Name)})
	}
	return out
}

// applyDate resolves the message timestamp.
//
// Preference order is deliberate: the Date header is what the customer's mail
// client claimed and is the only value that survives a message being forwarded
// or copied, while INTERNALDATE is the server's arrival time. A missing or
// unparseable Date header falls back to INTERNALDATE and records the fact, so a
// sorting bug in the inbox UI can be traced to a broken sender rather than to
// this adapter.
func applyDate(msg *email.InboundMessage, env *enmime.Envelope, fallback *envelopeData, internalDate time.Time, notes *[]string) {
	if t, err := env.Date(); err == nil && !t.IsZero() {
		msg.Date = t.UTC()
		return
	}
	if fallback != nil && !fallback.Date.IsZero() {
		msg.Date = fallback.Date.UTC()
		*notes = append(*notes, "Date header was missing or unparseable; server envelope time used")
		return
	}
	if !internalDate.IsZero() {
		msg.Date = internalDate.UTC()
		*notes = append(*notes, "Date header was missing or unparseable; INTERNALDATE used")
		return
	}
	*notes = append(*notes, "no usable date on this message")
}

// applyBodies records the text and HTML bodies enmime produced, noting when a
// part had to be dropped because the message was capped mid-body.
func applyBodies(msg *email.InboundMessage, env *enmime.Envelope, f fetchedMessage, notes *[]string) {
	if msg.TextBody == "" && msg.HTMLBody == "" && len(f.Body) > 0 && !f.Truncated {
		*notes = append(*notes, "message carried no readable text or html part")
	}
	// A truncated message usually loses the closing boundary, so the last part
	// is missing. Say so explicitly: "empty body" and "body was capped" need
	// different remedies.
	if f.Truncated && msg.TextBody == "" && msg.HTMLBody == "" {
		*notes = append(*notes, "text parts were lost because the message was capped mid-body")
	}
}

// applyAttachments converts MIME parts into contract attachments.
//
// The caller owns the bytes: Content is a ReadCloser over the already-decoded
// part in memory, and this adapter never writes a file. Two ceilings apply, and
// both are recorded in ParseNote rather than dropped silently, because a support
// agent looking at a thread must be able to see that a 40 MB video existed even
// though this platform chose not to store it.
func applyAttachments(msg *email.InboundMessage, env *enmime.Envelope, limits email.Limits, notes *[]string) {
	parts := payloadParts(env)

	enumerated := 0
	skippedSize := 0
	skippedOverflow := 0
	for _, p := range parts {
		if p == nil {
			continue
		}
		size := int64(len(p.Content))

		if enumerated >= limits.MaxAttachments {
			skippedOverflow++
			continue
		}
		enumerated++

		if size > limits.MaxAttachmentBytes {
			skippedSize++
			*notes = append(*notes, fmt.Sprintf("attachment %q (%s, %d bytes) skipped: exceeds the %d byte limit",
				attachmentName(p), attachmentType(p), size, limits.MaxAttachmentBytes))
			continue
		}

		msg.Attachments = append(msg.Attachments, email.Attachment{
			Filename:    attachmentName(p),
			ContentType: attachmentType(p),
			Size:        size,
			Content:     io.NopCloser(bytes.NewReader(p.Content)),
			Inline:      isInlinePart(p, env),
		})
	}
	if skippedSize > 0 {
		*notes = append(*notes, fmt.Sprintf("%d attachment(s) were skipped for exceeding the size ceiling", skippedSize))
	}
	if skippedOverflow > 0 {
		*notes = append(*notes, fmt.Sprintf("%d further attachment(s) not enumerated: over the %d attachment limit",
			skippedOverflow, limits.MaxAttachments))
	}
}

// payloadParts collects every MIME part that carries customer content, in the
// order the message declares them.
//
// Inlines and Attachments are the buckets named by Content-Disposition, but a
// part with a Content-ID and no disposition at all — the usual shape of an inline
// image in an email signature, and of a forwarded message — lands in enmime's
// third bucket instead. Reading only the two familiar ones would drop those bytes
// with no trace, so all three buckets are collected and the part tree puts them
// back in wire order.
func payloadParts(env *enmime.Envelope) []*enmime.Part {
	seen := make(map[*enmime.Part]struct{}, len(env.Attachments)+len(env.Inlines)+len(env.OtherParts))
	for _, bucket := range [][]*enmime.Part{env.Inlines, env.Attachments, env.OtherParts} {
		for _, p := range bucket {
			seen[p] = struct{}{}
		}
	}
	return env.Root.DepthMatchAll(func(p *enmime.Part) bool {
		_, ok := seen[p]
		return ok
	})
}

// isInlinePart reports whether a part is referenced from the HTML body by CID.
// enmime already separates Inlines from Attachments, but a part with a Content-ID
// inside a multipart/related is inline even when its disposition says otherwise.
func isInlinePart(p *enmime.Part, env *enmime.Envelope) bool {
	if p.ContentID != "" {
		return true
	}
	for _, cand := range env.Inlines {
		if cand == p {
			return true
		}
	}
	return strings.EqualFold(p.Disposition, "inline")
}

// attachmentName returns the display filename, falling back to the Content-ID
// because plenty of real messages attach a PDF with no filename at all.
//
// Neither name is trusted: both come from the wire, and both end up in a stored
// column and in a download header, so they are sanitized the same way the
// outbound serializer sanitizes its own.
func attachmentName(p *enmime.Part) string {
	if n := strings.TrimSpace(p.FileName); n != "" {
		return sanitizeForFilename(n)
	}
	if cid := strings.TrimSpace(p.ContentID); cid != "" {
		return "unnamed-" + sanitizeForFilename(cid)
	}
	return "unnamed"
}

// attachmentType returns the part's declared media type, defaulting to
// application/octet-stream the way MIME itself instructs.
func attachmentType(p *enmime.Part) string {
	if t := strings.TrimSpace(p.ContentType); t != "" {
		return t
	}
	return "application/octet-stream"
}

// maxFilenameRunes bounds a sanitized name so a hostile 4 KB filename cannot
// grow a stored column or a download header.
const maxFilenameRunes = 64

// sanitizeForFilename keeps letters and digits of any script, because a
// customer's "reçu-juillet.pdf" is not garbage, and replaces everything else —
// separators, control bytes, quoting punctuation — with an underscore, so a name
// this package did not choose cannot break out of a path or a header. Truncation
// counts runes, not bytes, so it can never split a multi-byte character.
func sanitizeForFilename(s string) string {
	var b strings.Builder
	for n, r := range s {
		if n == maxFilenameRunes {
			break
		}
		switch r {
		case '-', '_', '.':
			b.WriteRune(r)
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
				b.WriteRune(r)
			} else {
				b.WriteRune('_')
			}
		}
	}
	return b.String()
}

// applyParseErrors records the enmime warnings that matter.
//
// Only severe errors are reported. enmime flags every oddity in the wild (a
// missing boundary in a forwarded message, a charset mismatch) and the platform's
// job is to surface the ones where content was actually lost.
func applyParseErrors(env *enmime.Envelope, notes *[]string) {
	for _, e := range env.Errors {
		if e == nil || !e.Severe {
			continue
		}
		if len(*notes) >= maxParseNotes {
			*notes = append(*notes, "…further parse warnings suppressed")
			return
		}
		*notes = append(*notes, fmt.Sprintf("MIME warning [%s]: %s", e.Name, truncateOneLine(e.Detail, 160)))
	}
}

// applyEnvelope fills whatever the server's ENVELOPE knows.
func applyEnvelope(msg *email.InboundMessage, e *envelopeData) {
	if e == nil {
		return
	}
	msg.Subject = e.Subject
	if len(e.From) > 0 {
		msg.From = e.From[0]
	}
	msg.To = e.To
	msg.Cc = e.Cc
	if e.MessageID != "" {
		msg.InternetMessageID = normalizeMessageID(e.MessageID)
	}
	if len(e.InReplyTo) > 0 {
		msg.InReplyTo = normalizeMessageID(e.InReplyTo[0])
	}
	msg.References = append(msg.References, e.References...)
	if !e.Date.IsZero() {
		msg.Date = e.Date.UTC()
	}
}

// joinNotes serializes notes, and returns "" when there are none so the column
// stays empty rather than storing a formatting artifact.
func joinNotes(notes []string) string {
	if len(notes) == 0 {
		return ""
	}
	if len(notes) > maxParseNotes {
		notes = append(notes[:maxParseNotes], fmt.Sprintf("…%d more", len(notes)-maxParseNotes))
	}
	return strings.Join(notes, "; ")
}
