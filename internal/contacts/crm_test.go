package contacts

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestValidateCustomFieldValuesUsesDefinitionTypes(t *testing.T) {
	definitions := []FieldDefinition{{Name: "Seats", Type: "number"}, {Name: "Plan", Type: "single_choice", Choices: []string{"Basic", "Pro"}}}
	if err := validateCustomFieldValues(definitions, map[string]json.RawMessage{"Seats": json.RawMessage(`12`), "Plan": json.RawMessage(`"Pro"`)}); err != nil {
		t.Fatalf("valid values rejected: %v", err)
	}
	err := validateCustomFieldValues(definitions, map[string]json.RawMessage{"Seats": json.RawMessage(`"12"`)})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected typed value validation error, got %v", err)
	}
}

func TestParseContactCSVReportsInvalidRows(t *testing.T) {
	inputs, rowErrors, _, err := parseContactCSV([]byte("display_name,company,email,phone,notes\nAda,,ada@example.com,,hello\n,,, ,no identity\n"))
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(inputs) != 1 || inputs[0].csvRow != 2 {
		t.Fatalf("expected one valid row 2, got %#v", inputs)
	}
	if len(rowErrors) != 1 || rowErrors[0].Row != 3 {
		t.Fatalf("expected a row 3 validation error, got %#v", rowErrors)
	}
}
