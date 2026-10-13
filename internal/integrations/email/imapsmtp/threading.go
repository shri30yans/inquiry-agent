package imapsmtp

import (
	"strings"
	"time"
)

// Threading is the difference between an inbox and a conversation, and it is
// built entirely out of three headers, so the rules for reading and writing them
// live in one file.
//
// Reading (inbound): In-Reply-To names the message being answered; References
// names the whole chain, oldest first. Both are angle-bracket-enclosed
// msg-id tokens, and real traffic contains several of them per header, empty
// brackets, bare brackets, and unbracketed identifiers copied out of a Message-ID
// by a script. normalizeMessageID is the only function that decides what a
// usable identifier is, and every other reader goes through it.
//
// Writing (outbound): In-Reply-To is the parent's Message-ID; References is the
// parent's References followed by the parent's Message-ID. That is the rule, and
// getting it wrong in either direction is what makes a thread look tangled in one
// client and flat in another.
//
// Bounds: a reply chain through a mailing list can carry hundreds of
// identifiers, and the whole list goes into every subsequent message.
// maxReferencesLength caps the serialized form, keeping the newest (last)
// identifiers, because they are the ones a client uses to place a message in the
// thread it is actually answering. Dropping the oldest is lossy in exactly the
// way RFC 5256's discussion of trimming assumes: the chain stays connected.

// maxReferencesEntries bounds how many message identifiers one References header
// carries. 100 is generous for real threads and small enough that the header
// cannot exceed a line-folded 8KB.
const maxReferencesEntries = 100

// maxReferencesLength bounds the serialized References value in bytes.
const maxReferencesLength = 4096

// maxMessageIDLength bounds one message identifier. RFC 5322 sets no limit, but
// a 10 KB identifier in a header is a storage problem, not mail.
const maxMessageIDLength = 512

// normalizeMessageID cleans a message identifier read from a header or from an
// IMAP ENVELOPE: it strips angle brackets and surrounding whitespace, rejects
// anything with inner whitespace or brackets (which cannot be a single msg-id),
// and clips pathological lengths. The result never contains angle brackets, so
// callers add them when serializing.
func normalizeMessageID(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "<")
	s = strings.TrimSuffix(s, ">")
	s = strings.TrimSpace(s)
	if s == "" || len(s) > maxMessageIDLength {
		return ""
	}
	// A msg-id is dot-atom or quoted-string; whitespace and brackets mean the
	// input was a list, a comment, or damage, and storing it would poison the
	// thread key.
	if strings.ContainsAny(s, " \t\r\n<>") {
		return ""
	}
	return s
}

// firstMessageID returns the first usable identifier in a header value that may
// hold several, which is what In-Reply-To looks like in replies to maillist
// traffic. Empty means the header held nothing usable.
func firstMessageID(raw string) string {
	for _, token := range splitMessageIDs(raw) {
		if id := normalizeMessageID(token); id != "" {
			return id
		}
	}
	return ""
}

// messageIDList returns every usable identifier in a header value, in order,
// with duplicates removed. Invalid tokens are skipped rather than truncating the
// list, because a malformed middle entry must not cost the thread its ends.
func messageIDList(raw string) []string {
	tokens := splitMessageIDs(raw)
	if len(tokens) == 0 {
		return nil
	}
	out := make([]string, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		id := normalizeMessageID(token)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// splitMessageIDs extracts the identifier tokens from a header value.
//
// Bracketed tokens are scanned out in order, which handles the normal "<a> <b>",
// the unspaced "<a><b>" some gateways emit, and a value clipped mid-list by a
// length limit ("<a> <b"). When the value carries no brackets at all it is
// treated as a bare, space-or-comma separated list, because that is what a script
// copying Message-ID values into References produces.
func splitMessageIDs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	rest := raw
	for {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			break
		}
		closing := strings.IndexByte(rest[open:], '>')
		if closing < 0 {
			// Unterminated: the header was clipped. Keep the remainder as one
			// token rather than losing the tail of the chain.
			out = append(out, strings.TrimSpace(rest[open+1:]))
			break
		}
		// closing is an offset from rest[open], so the '>' sits at open+closing:
		// the token is what lies between them, and the scan resumes after it.
		end := open + closing
		out = append(out, rest[open+1:end])
		rest = rest[end+1:]
	}
	if len(out) > 0 {
		return out
	}
	return strings.FieldsFunc(raw, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' })
}

// buildReferences computes the References value for a reply.
//
// parentReferences is the parent's own References, parentMessageID is the
// parent's Message-ID. The result is the parent chain plus the parent, deduped
// and bounded. It never contains the new message's own identifier, which is the
// classic self-referential loop some clients fall into.
func buildReferences(parentReferences []string, parentMessageID string) []string {
	parent := normalizeMessageID(parentMessageID)
	if len(parentReferences) == 0 && parent == "" {
		return nil
	}

	out := make([]string, 0, len(parentReferences)+1)
	seen := make(map[string]struct{}, len(parentReferences)+1)
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}

	for _, ref := range parentReferences {
		add(normalizeMessageID(ref))
	}
	add(parent)

	// The entry cap is applied before the byte cap, so an enormous identifier
	// list is shortened by count first and by length second.
	if len(out) > maxReferencesEntries {
		out = out[len(out)-maxReferencesEntries:]
	}
	return trimReferences(out)
}

// trimReferences enforces the byte ceiling by dropping from the front, which are
// the oldest ancestors. Order is preserved, and the newest identifier — the one
// a client matches on — always survives.
func trimReferences(in []string) []string {
	if len(in) == 0 {
		return in
	}
	size := 0
	for _, id := range in {
		size += len(id) + 3 // "<id> "
	}
	out := in
	for size > maxReferencesLength && len(out) > 1 {
		drop := len(out[0]) + 3
		out = out[1:]
		size -= drop
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// referencesHeaderValue serializes identifiers for the References header, adding
// the angle brackets RFC 5322 requires.
func referencesHeaderValue(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	var b strings.Builder
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('<')
		b.WriteString(id)
		b.WriteByte('>')
	}
	return b.String()
}

// inReplyToHeaderValue wraps one identifier for the In-Reply-To header. An empty
// identifier produces an empty header value, which callers omit entirely rather
// than send "In-Reply-To: ".
func inReplyToHeaderValue(id string) string {
	id = normalizeMessageID(id)
	if id == "" {
		return ""
	}
	return "<" + id + ">"
}

// generateMessageID builds the identifier for an outbound message: the local part
// followed by @ and the account domain.
//
// A Message-ID has to be globally unique forever, so a timestamp or a counter
// alone is not enough, and an identifier minted here must not collide with one a
// different deployment mints. The caller therefore passes a UUID (ids.New) as the
// local part and the account's own domain, which is the part that carries the
// uniqueness. An account with no domain gets "localhost", which is legal,
// explicitly local, and visible as such in the header rather than disguised.
func generateMessageID(local, domain string, now time.Time) string {
	if domain == "" {
		domain = "localhost"
	}
	local = sanitizeLocal(local)
	if local == "" {
		if now.IsZero() {
			now = time.Now()
		}
		local = sanitizeLocal(now.UTC().Format("20060102T150405.000000000"))
	}
	return local + "@" + domain
}

// sanitizeLocal keeps an identifier safe to place inside a msg-id: no whitespace,
// no specials, no leading dot.
func sanitizeLocal(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '+', r == '=', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if len(out) > 180 {
		out = out[:180]
	}
	return out
}
