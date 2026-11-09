package agents

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

var ErrInvalidQualificationFields = errors.New("agent qualification fields are invalid")

type QualificationField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

var qualificationKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func normalizeQualificationFields(fields []QualificationField) ([]QualificationField, error) {
	if len(fields) > 20 {
		return nil, ErrInvalidQualificationFields
	}
	seen := make(map[string]bool, len(fields))
	result := make([]QualificationField, 0, len(fields))
	for _, field := range fields {
		field.Key = strings.TrimSpace(field.Key)
		field.Label = strings.TrimSpace(field.Label)
		if !qualificationKeyPattern.MatchString(field.Key) || seen[field.Key] || utf8.RuneCountInString(field.Label) < 1 || utf8.RuneCountInString(field.Label) > 100 {
			return nil, ErrInvalidQualificationFields
		}
		switch field.Type {
		case "text", "email", "phone", "number", "choice":
		default:
			return nil, ErrInvalidQualificationFields
		}
		seen[field.Key] = true
		result = append(result, field)
	}
	return result, nil
}
