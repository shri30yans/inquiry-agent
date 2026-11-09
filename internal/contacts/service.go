// Package contacts owns contact validation and use cases. A repository handles
// persistence, while HTTP maps domain results to transport status codes.
package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrInvalidInput marks contact input that fails domain validation.
	ErrInvalidInput = errors.New("contacts: invalid input")
	// ErrNotFound marks a missing or inactive contact.
	ErrNotFound = errors.New("contacts: not found")
	// ErrDuplicateIdentity marks an email or phone already assigned in a workspace.
	ErrDuplicateIdentity = errors.New("contacts: identity already belongs to a contact")
)

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// Repository is the persistence contract consumed by the contacts service.
// Its methods describe contact use cases rather than exposing generic CRUD.
type Repository interface {
	List(ctx context.Context, org, query string, limit, offset int) (ListResult, error)
	Create(ctx context.Context, org string, input Input) (string, error)
	Update(ctx context.Context, org, id string, input Input) error
	Get(ctx context.Context, org, id string) (Detail, error)
	LinkVerifiedWebsiteIdentity(ctx context.Context, org, accountID, conversationID, externalID, email, name string) (string, error)
	SaveSelfReportedWebsiteFields(ctx context.Context, org, accountID, conversationID string, fields SelfReportedWebsiteFields) (string, error)
	crmRepository
}

// Service validates contact input and coordinates contact operations.
type Service struct {
	repository Repository
}

// NewService constructs the contacts service.
func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("contacts: repository is required")
	}
	return &Service{repository: repository}, nil
}

// Input contains the editable contact fields accepted by create and update.
type Input struct {
	DisplayName  string                     `json:"display_name"`
	Company      string                     `json:"company"`
	Notes        string                     `json:"notes"`
	Tags         []string                   `json:"tags"`
	CustomFields map[string]json.RawMessage `json:"custom_fields"`
	Email        string                     `json:"email"`
	Phone        string                     `json:"phone"`
	csvRow       int
}

// Identity is one verified or manually entered contact address.
type Identity struct {
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	Channel    string `json:"channel"`
	VerifiedBy string `json:"verified_by"`
}

type FieldValue struct {
	Key        string          `json:"key"`
	Type       string          `json:"type"`
	Value      json.RawMessage `json:"value"`
	Provenance string          `json:"provenance"`
}

// SelfReportedWebsiteFields are values a visitor chose to share. They never
// establish a verified identity.
type SelfReportedWebsiteFields struct {
	Email               string                     `json:"email,omitempty"`
	Phone               string                     `json:"phone,omitempty"`
	Name                string                     `json:"name,omitempty"`
	QualificationFields []SelfReportedField        `json:"qualification_fields,omitempty"`
	QualificationValues map[string]json.RawMessage `json:"-"`
}

type SelfReportedField struct {
	Key   string          `json:"key"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

// FieldErrors reports validation feedback against the submitted field names.
type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "contacts: invalid self-reported fields" }

// Conversation is a compact view of one conversation linked to a contact.
type Conversation struct {
	ID            string     `json:"id"`
	Channel       string     `json:"channel"`
	Subject       string     `json:"subject"`
	Status        string     `json:"status"`
	LastMessageAt *time.Time `json:"last_message_at"`
	Preview       string     `json:"preview"`
}

// Item is one contact in the directory list.
type Item struct {
	ID                string                     `json:"id"`
	DisplayName       string                     `json:"display_name"`
	Company           string                     `json:"company"`
	Notes             string                     `json:"notes"`
	Tags              []string                   `json:"tags"`
	LifecycleStage    string                     `json:"lifecycle_stage"`
	CustomFields      map[string]json.RawMessage `json:"custom_fields"`
	ConversationCount int                        `json:"conversation_count"`
	LastActiveAt      *time.Time                 `json:"last_active_at"`
	UpdatedAt         time.Time                  `json:"updated_at"`
}

// ListResult is one bounded contact page.
type ListResult struct {
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
}

// Detail is a contact with its identities and recent conversations.
type Detail struct {
	ID             string                     `json:"id"`
	DisplayName    string                     `json:"display_name"`
	Company        string                     `json:"company"`
	Notes          string                     `json:"notes"`
	Tags           []string                   `json:"tags"`
	LifecycleStage string                     `json:"lifecycle_stage"`
	CustomFields   map[string]json.RawMessage `json:"custom_fields"`
	FieldValues    []FieldValue               `json:"field_values"`
	Identities     []Identity                 `json:"identities"`
	Conversations  []Conversation             `json:"conversations"`
	CreatedAt      time.Time                  `json:"created_at"`
	UpdatedAt      time.Time                  `json:"updated_at"`
}

// Normalize trims and validates an input before it reaches persistence.
func Normalize(in *Input, includeIdentities bool) error {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Company = strings.TrimSpace(in.Company)
	in.Notes = strings.TrimSpace(in.Notes)
	in.Email = strings.TrimSpace(in.Email)
	in.Phone = strings.TrimSpace(in.Phone)
	if utf8.RuneCountInString(in.DisplayName) > 160 || utf8.RuneCountInString(in.Company) > 160 || utf8.RuneCountInString(in.Notes) > 5000 {
		return invalid("name, company, or notes exceed their length limit")
	}
	if in.DisplayName == "" && in.Company == "" {
		return invalid("add a contact name or company")
	}
	if len(in.Tags) > 40 {
		return invalid("a contact can have at most 40 tags")
	}
	tags := make([]string, 0, len(in.Tags))
	seen := map[string]bool{}
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > 40 {
			return invalid("each tag must be 40 characters or fewer")
		}
		key := strings.ToLower(tag)
		if !seen[key] {
			tags = append(tags, tag)
			seen[key] = true
		}
	}
	in.Tags = tags
	if in.CustomFields == nil {
		in.CustomFields = map[string]json.RawMessage{}
	}
	if len(in.CustomFields) > 30 {
		return invalid("a contact can have at most 30 custom fields")
	}
	for key := range in.CustomFields {
		if strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > 64 {
			return invalid("custom field names must be 1 to 64 characters")
		}
	}
	customJSON, err := json.Marshal(in.CustomFields)
	if err != nil || len(customJSON) > 16000 {
		return invalid("custom fields must be valid JSON smaller than 16 KB")
	}
	if includeIdentities {
		if in.Email != "" {
			address, err := mail.ParseAddress(in.Email)
			if err != nil || address.Address != in.Email {
				return invalid("enter a valid email address")
			}
			in.Email = strings.ToLower(address.Address)
		}
		if in.Phone != "" && !phonePattern.MatchString(in.Phone) {
			return invalid("phone must use international format, such as +14155552671")
		}
	}
	return nil
}

// List validates paging and search input before loading one contact page.
func (s *Service) List(ctx context.Context, org, query string, limit, offset int) (ListResult, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > 120 || limit < 1 || limit > 200 || offset < 0 || offset > 1_000_000 {
		return ListResult{}, invalid("invalid contact list page or search")
	}
	return s.repository.List(ctx, org, query, limit, offset)
}

// Create validates and persists a contact and its identities atomically.
func (s *Service) Create(ctx context.Context, org string, in Input) (string, error) {
	if err := Normalize(&in, true); err != nil {
		return "", err
	}
	definitions, err := s.repository.FieldDefinitions(ctx, org)
	if err != nil {
		return "", err
	}
	if err := validateCustomFieldValues(definitions, in.CustomFields); err != nil {
		return "", err
	}
	return s.repository.Create(ctx, org, in)
}

// Update validates and persists editable contact fields.
func (s *Service) Update(ctx context.Context, org, id string, in Input) error {
	if err := Normalize(&in, false); err != nil {
		return err
	}
	definitions, err := s.repository.FieldDefinitions(ctx, org)
	if err != nil {
		return err
	}
	if err := validateCustomFieldValues(definitions, in.CustomFields); err != nil {
		return err
	}
	return s.repository.Update(ctx, org, id, in)
}

// Get returns a contact with its identities and recent conversations.
func (s *Service) Get(ctx context.Context, org, id string) (Detail, error) {
	return s.repository.Get(ctx, org, id)
}

// LinkVerifiedWebsiteIdentity links a signed website identity to the visitor's current conversation.
func (s *Service) LinkVerifiedWebsiteIdentity(ctx context.Context, org, accountID, conversationID, externalID, email, name string) (string, error) {
	externalID = strings.TrimSpace(externalID)
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if externalID == "" || len(externalID) > 200 || len(email) > 254 || len(name) > 160 ||
		!utf8.ValidString(externalID) || !utf8.ValidString(name) || strings.ContainsAny(externalID+name, "\x00\r\n") {
		return "", ErrInvalidInput
	}
	if email != "" {
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return "", ErrInvalidInput
		}
	}
	return s.repository.LinkVerifiedWebsiteIdentity(ctx, org, accountID, conversationID, externalID, email, name)
}

type inputError string

func (e inputError) Error() string        { return string(e) }
func (e inputError) Is(target error) bool { return target == ErrInvalidInput }

func invalid(message string) error { return inputError(message) }
