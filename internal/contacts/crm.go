package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var ErrImportConflict = errors.New("contacts: import id was already used with different content")
var ErrAlreadyMerged = errors.New("contacts: source contact is already merged")

type FieldDefinition struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Choices []string `json:"choices"`
}

type TimelineItem struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	At    time.Time `json:"at"`
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
}

type TimelinePage struct {
	Items      []TimelineItem `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

type ImportRowError struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}
type ImportResult struct {
	Created int              `json:"created"`
	Errors  []ImportRowError `json:"errors"`
}

type crmRepository interface {
	FieldDefinitions(context.Context, string) ([]FieldDefinition, error)
	CreateFieldDefinition(context.Context, string, FieldDefinition) (string, error)
	SetLifecycle(context.Context, string, string, string, string) error
	Timeline(context.Context, string, string, time.Time, string, int) (TimelinePage, error)
	ImportCSV(context.Context, string, string, [32]byte, []Input, []ImportRowError) (ImportResult, error)
	ExportCSV(context.Context, string) ([][]string, error)
	Merge(context.Context, string, string, string, string, string) error
}

func (s *Service) FieldDefinitions(ctx context.Context, org string) ([]FieldDefinition, error) {
	return s.repository.FieldDefinitions(ctx, org)
}

func (s *Service) CreateFieldDefinition(ctx context.Context, org string, field FieldDefinition) (string, error) {
	field.Name = strings.TrimSpace(field.Name)
	if field.Name == "" || len(field.Name) > 64 {
		return "", invalid("field name must be 1 to 64 characters")
	}
	switch field.Type {
	case "text", "number", "date":
		if len(field.Choices) != 0 {
			return "", invalid("only single choice fields can define choices")
		}
	case "single_choice":
		if len(field.Choices) < 1 || len(field.Choices) > 50 {
			return "", invalid("single choice fields need 1 to 50 choices")
		}
	default:
		return "", invalid("unsupported custom field type")
	}
	seen := map[string]bool{}
	for i, choice := range field.Choices {
		field.Choices[i] = strings.TrimSpace(choice)
		if field.Choices[i] == "" || len(field.Choices[i]) > 100 || seen[field.Choices[i]] {
			return "", invalid("choices must be unique non-empty values up to 100 characters")
		}
		seen[field.Choices[i]] = true
	}
	return s.repository.CreateFieldDefinition(ctx, org, field)
}

func (s *Service) SetLifecycle(ctx context.Context, org, id, stage, actor string) error {
	switch stage {
	case "lead", "qualified", "customer", "churned":
	default:
		return invalid("invalid lifecycle stage")
	}
	return s.repository.SetLifecycle(ctx, org, id, stage, actor)
}

func (s *Service) Timeline(ctx context.Context, org, id string, before time.Time, beforeID string, limit int) (TimelinePage, error) {
	if limit < 1 || limit > 100 {
		return TimelinePage{}, invalid("timeline limit must be between 1 and 100")
	}
	return s.repository.Timeline(ctx, org, id, before, beforeID, limit)
}

func (s *Service) ImportCSV(ctx context.Context, org, importID string, body []byte) (ImportResult, error) {
	if len(body) > 1<<20 {
		return ImportResult{}, invalid("CSV import exceeds 1 MiB")
	}
	if ids.Validate(importID) != nil {
		return ImportResult{}, invalid("import_id must be a UUID")
	}
	inputs, rowErrors, hash, err := parseContactCSV(body)
	if err != nil {
		return ImportResult{}, err
	}
	return s.repository.ImportCSV(ctx, org, importID, hash, inputs, rowErrors)
}

func (s *Service) ExportCSV(ctx context.Context, org string) ([][]string, error) {
	return s.repository.ExportCSV(ctx, org)
}

func (s *Service) Merge(ctx context.Context, org, source, target, actor, reason string) error {
	reason = strings.TrimSpace(reason)
	if source == target || strings.TrimSpace(reason) == "" || len(reason) > 1000 {
		return invalid("merge requires distinct contacts and an audit reason")
	}
	if ids.Validate(source) != nil || ids.Validate(target) != nil {
		return invalid("merge contact identifiers must be UUIDs")
	}
	return s.repository.Merge(ctx, org, source, target, actor, reason)
}

func validateCustomFieldValues(definitions []FieldDefinition, values map[string]json.RawMessage) error {
	byName := make(map[string]FieldDefinition, len(definitions))
	for _, definition := range definitions {
		byName[definition.Name] = definition
	}
	for name, raw := range values {
		definition, ok := byName[name]
		if !ok {
			return invalid(fmt.Sprintf("unknown custom field %q", name))
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return invalid("custom field value is invalid JSON")
		}
		valid := false
		switch definition.Type {
		case "text":
			_, valid = value.(string)
		case "number":
			_, valid = value.(float64)
		case "date":
			text, ok := value.(string)
			if ok {
				_, err := time.Parse("2006-01-02", text)
				valid = err == nil
			}
		case "single_choice":
			text, ok := value.(string)
			if ok {
				for _, choice := range definition.Choices {
					if text == choice {
						valid = true
						break
					}
				}
			}
		}
		if !valid {
			return invalid(fmt.Sprintf("custom field %q has the wrong type or value", name))
		}
	}
	return nil
}
