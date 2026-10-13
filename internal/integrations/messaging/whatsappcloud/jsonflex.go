package whatsappcloud

import (
	"fmt"
	"strconv"
	"strings"
)

// flexInt decodes a byte count that the provider may send either as a JSON number
// or as a quoted decimal.
//
// WhatsApp's file_size has shipped in both forms across API versions and endpoints.
// A decoder that refuses one of them turns a customer's photo into a webhook
// delivery that failed to parse, which is the kind of breakage that only appears in
// production, so both forms are accepted here and anything else is an error rather
// than a silent zero.
type flexInt int64

// UnmarshalJSON implements json.Unmarshaler.
func (f *flexInt) UnmarshalJSON(data []byte) error {
	trimmed := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if trimmed == "" || trimmed == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return fmt.Errorf("whatsappcloud: %q is not a byte count", truncateOneLine(trimmed, 24))
	}
	*f = flexInt(v)
	return nil
}

// bytes returns the value with the negative case clamped to zero: a provider that
// reports a negative size has said nothing usable, and 0 means "unknown" to every
// caller that reads it.
func (f flexInt) bytes() int64 {
	if f < 0 {
		return 0
	}
	return int64(f)
}
