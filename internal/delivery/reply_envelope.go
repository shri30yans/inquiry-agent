package delivery

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func normalizeReplyEnvelope(channel string, envelope ReplyEnvelope) (ReplyEnvelope, error) {
	envelope.FromAddress = strings.TrimSpace(envelope.FromAddress)
	envelope.FromName = strings.TrimSpace(envelope.FromName)
	envelope.InReplyTo = strings.TrimSpace(envelope.InReplyTo)
	envelope.ListID = strings.TrimSpace(envelope.ListID)
	envelope.ThreadID = strings.TrimSpace(envelope.ThreadID)
	if channel == "email" {
		from, err := canonicalMailbox(ReplyMailbox{Address: envelope.FromAddress})
		if err != nil {
			return ReplyEnvelope{}, err
		}
		envelope.FromAddress = from.Address
	} else if channel == "website" {
		if !websiteAccountAddress(envelope.FromAddress) {
			return ReplyEnvelope{}, errors.New("inbox: invalid website sender")
		}
	} else if envelope.FromAddress != "" {
		phone := messaging.NormalizeNumberIdentity(envelope.FromAddress)
		if phone == "" {
			return ReplyEnvelope{}, errors.New("inbox: invalid messaging sender")
		}
		envelope.FromAddress = phone
	}
	var err error
	if envelope.To, err = normalizeMailboxes(channel, envelope.To); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.Cc, err = normalizeMailboxes(channel, envelope.Cc); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.Bcc, err = normalizeMailboxes(channel, envelope.Bcc); err != nil {
		return ReplyEnvelope{}, err
	}
	if envelope.ReplyTo != nil {
		if channel == "email" {
			mailbox, err := canonicalMailbox(*envelope.ReplyTo)
			if err != nil {
				return ReplyEnvelope{}, err
			}
			envelope.ReplyTo = &mailbox
		} else {
			envelope.ReplyTo.Address = strings.TrimSpace(envelope.ReplyTo.Address)
			envelope.ReplyTo.DisplayName = strings.TrimSpace(envelope.ReplyTo.DisplayName)
			if channel == "website" && envelope.ReplyTo.Address != "" && !websiteVisitorAddress(envelope.ReplyTo.Address) {
				return ReplyEnvelope{}, errors.New("inbox: invalid website reply-to")
			}
		}
		if envelope.ReplyTo.Address == "" {
			envelope.ReplyTo = nil
		}
	}
	refs := make([]string, 0, len(envelope.References))
	for _, ref := range envelope.References {
		if ref = strings.TrimSpace(ref); ref != "" {
			refs = append(refs, ref)
		}
	}
	envelope.References = refs
	if len(envelope.References) == 0 {
		envelope.References = nil
	}
	if len(envelope.Metadata) != 0 {
		var value any
		if err := json.Unmarshal(envelope.Metadata, &value); err != nil {
			return ReplyEnvelope{}, fmt.Errorf("inbox: invalid reply envelope metadata: %w", err)
		}
		normalized, err := json.Marshal(value)
		if err != nil {
			return ReplyEnvelope{}, err
		}
		if string(normalized) == "{}" || string(normalized) == "null" {
			envelope.Metadata = nil
		} else {
			envelope.Metadata = normalized
		}
	} else {
		envelope.Metadata = nil
	}
	return envelope, nil
}

func websiteAccountAddress(address string) bool {
	return strings.HasPrefix(address, "website-") && ids.Validate(strings.TrimPrefix(address, "website-")) == nil
}

func websiteVisitorAddress(address string) bool {
	return strings.HasPrefix(address, "visitor:") && ids.Validate(strings.TrimPrefix(address, "visitor:")) == nil
}

func websiteAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	if len(mailboxes) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		address := strings.TrimSpace(mailbox.Address)
		if !websiteVisitorAddress(address) {
			return nil, errors.New("inbox: invalid website recipient")
		}
		out = append(out, address)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeMailboxes(channel string, mailboxes []ReplyMailbox) ([]ReplyMailbox, error) {
	if len(mailboxes) == 0 {
		return nil, nil
	}
	out := make([]ReplyMailbox, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		if channel == "email" {
			canonical, err := canonicalMailbox(mailbox)
			if err != nil {
				return nil, err
			}
			out = append(out, canonical)
		} else if channel == "website" {
			mailbox.Address = strings.TrimSpace(mailbox.Address)
			mailbox.DisplayName = strings.TrimSpace(mailbox.DisplayName)
			if !websiteVisitorAddress(mailbox.Address) {
				return nil, errors.New("inbox: invalid website recipient")
			}
			out = append(out, mailbox)
		} else {
			phone := messaging.NormalizeNumberIdentity(mailbox.Address)
			if phone == "" {
				return nil, errors.New("inbox: invalid messaging recipient")
			}
			mailbox.Address = phone
			mailbox.DisplayName = strings.TrimSpace(mailbox.DisplayName)
			out = append(out, mailbox)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.ToLower(out[i].Address) + "\x00" + strings.ToLower(out[i].DisplayName)
		right := strings.ToLower(out[j].Address) + "\x00" + strings.ToLower(out[j].DisplayName)
		return left < right
	})
	return out, nil
}

func canonicalMailbox(mailbox ReplyMailbox) (ReplyMailbox, error) {
	parsed, err := mail.ParseAddress(formatMailbox(mailbox))
	if err != nil || !strings.Contains(parsed.Address, "@") {
		return ReplyMailbox{}, errors.New("inbox: invalid reply mailbox")
	}
	return ReplyMailbox{Address: strings.ToLower(strings.TrimSpace(parsed.Address)), DisplayName: strings.TrimSpace(parsed.Name)}, nil
}

func normalizeAttachmentIDs(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "" {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	unique := out[:0]
	for _, value := range out {
		if len(unique) == 0 || unique[len(unique)-1] != value {
			unique = append(unique, value)
		}
	}
	return unique
}

func mailboxAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	addresses := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		parsed, err := mail.ParseAddress(formatMailbox(mailbox))
		if err != nil || !strings.Contains(parsed.Address, "@") {
			return nil, errors.New("inbox: invalid reply mailbox")
		}
		addresses = append(addresses, parsed.Address)
	}
	return addresses, nil
}

func messagingAddresses(mailboxes []ReplyMailbox) ([]string, error) {
	addresses := make([]string, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		address := messaging.NormalizeNumberIdentity(mailbox.Address)
		if address == "" {
			return nil, errors.New("inbox: invalid messaging recipient")
		}
		addresses = append(addresses, address)
	}
	return addresses, nil
}

func formatMailbox(mailbox ReplyMailbox) string {
	if strings.TrimSpace(mailbox.DisplayName) == "" {
		return strings.TrimSpace(mailbox.Address)
	}
	return (&mail.Address{Name: mailbox.DisplayName, Address: mailbox.Address}).String()
}

func contentHash(body string) string {
	digest := sha256.Sum256([]byte(body))
	return fmt.Sprintf("%x", digest[:])
}

func newInternetMessageID(fromAddress string) string {
	address, err := mail.ParseAddress(fromAddress)
	domain := "inquiry-agent.local"
	if err == nil {
		if _, candidate, ok := strings.Cut(address.Address, "@"); ok && strings.TrimSpace(candidate) != "" {
			domain = candidate
		}
	}
	return "reply-" + ids.New() + "@" + domain
}

// NewInternetMessageID returns a stable RFC 5322 identifier to persist before
// a provider call. A caller must reuse the same value for that reservation.
func NewInternetMessageID(fromAddress string) string { return newInternetMessageID(fromAddress) }
