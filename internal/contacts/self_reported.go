package contacts

import (
	"context"
	"encoding/json"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

var contactFieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// SaveSelfReportedWebsiteFields validates and links visitor-provided values
// through the contact domain. Such values are stored with self-reported provenance.
func (s *Service) SaveSelfReportedWebsiteFields(ctx context.Context, org, accountID, conversationID string, fields SelfReportedWebsiteFields) (string, error) {
	fields.Email = strings.ToLower(strings.TrimSpace(fields.Email))
	fields.Phone = strings.TrimSpace(fields.Phone)
	fields.Name = strings.TrimSpace(fields.Name)
	invalid := FieldErrors{}
	if fields.Email != "" {
		address, err := mail.ParseAddress(fields.Email)
		if err != nil || address.Address != fields.Email {
			invalid["email"] = "Enter a valid email address."
		}
	}
	if fields.Phone != "" && !phonePattern.MatchString(fields.Phone) {
		invalid["phone"] = "Use international format, such as +14155552671."
	}
	if utf8.RuneCountInString(fields.Name) > 160 || strings.ContainsAny(fields.Name, "\x00\r\n") {
		invalid["name"] = "Name must be 160 characters or fewer."
	}
	seen := map[string]bool{}
	for _, field := range fields.QualificationFields {
		if !contactFieldKeyPattern.MatchString(field.Key) || seen[field.Key] {
			invalid[field.Key] = "This field is invalid."
			continue
		}
		seen[field.Key] = true
		var value any
		if json.Unmarshal(field.Value, &value) != nil {
			invalid[field.Key] = "Enter a valid value."
			continue
		}
		valid := false
		switch field.Type {
		case "text", "choice":
			text, ok := value.(string)
			valid = ok && strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 500
		case "email":
			text, ok := value.(string)
			if ok {
				address, err := mail.ParseAddress(text)
				valid = err == nil && address.Address == text
			}
		case "phone":
			text, ok := value.(string)
			valid = ok && phonePattern.MatchString(text)
		case "number":
			_, valid = value.(float64)
		}
		if !valid {
			invalid[field.Key] = "Enter a valid value for this field."
		}
	}
	if len(invalid) > 0 {
		return "", invalid
	}
	if fields.Email == "" && fields.Phone == "" && fields.Name == "" && len(fields.QualificationFields) == 0 {
		return "", FieldErrors{"email": "Share a contact detail or skip this request."}
	}
	return s.repository.SaveSelfReportedWebsiteFields(ctx, org, accountID, conversationID, fields)
}
