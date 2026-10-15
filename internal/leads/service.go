// Package leads owns lead validation and use cases. Persistence is provided by
// a feature-specific repository so HTTP remains a transport adapter.
package leads

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	// ErrInvalidInput marks lead input that fails domain validation.
	ErrInvalidInput = errors.New("leads: invalid input")
	// ErrNotFound marks a missing lead in the requested workspace.
	ErrNotFound = errors.New("leads: not found")
	// ErrOwnerUnavailable marks a lead owner outside the active workspace.
	ErrOwnerUnavailable = errors.New("lead owner must be an active workspace member")
	// ErrConversationAlreadyLinked marks the active lead uniqueness constraint.
	ErrConversationAlreadyLinked = errors.New("an active lead is already linked to this conversation")
	// ErrConversationUnavailable marks a conversation outside the workspace.
	ErrConversationUnavailable = errors.New("the conversation is not available in this workspace")
	// ErrChangedElsewhere marks an optimistic concurrency conflict.
	ErrChangedElsewhere = errors.New("this lead changed in another session; refresh the pipeline before saving")
	// ErrLossReasonRequired marks an attempted lost transition without a reason.
	ErrLossReasonRequired = errors.New("add a reason before marking a lead lost")
)

var stages = map[string]bool{"new": true, "qualified": true, "proposal": true, "negotiation": true, "won": true, "lost": true}

// Repository exposes the lead operations consumed by the service.
type Repository interface {
	List(ctx context.Context, org string, filters Filters, limit, offset int) (ListResult, error)
	Create(ctx context.Context, org, actor string, input CreateInput) (string, error)
	Update(ctx context.Context, org, id, actor string, input UpdateInput) error
	Get(ctx context.Context, org, id string) (Lead, error)
}

// Service validates input and coordinates lead use cases through a repository.
type Service struct{ repository Repository }

// NewService constructs the lead service.
func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("leads: repository is required")
	}
	return &Service{repository: repository}, nil
}

// Lead is the pipeline representation of one opportunity.
type Lead struct {
	ID                  string     `json:"id"`
	Title               string     `json:"title"`
	ContactName         string     `json:"contact_name"`
	ContactEmail        string     `json:"contact_email"`
	Company             string     `json:"company"`
	ValueMinor          *int64     `json:"value_minor"`
	Currency            string     `json:"currency"`
	Stage               string     `json:"stage"`
	OwnerUserID         *string    `json:"owner_user_id"`
	OwnerName           string     `json:"owner_name"`
	ConversationID      *string    `json:"conversation_id"`
	ConversationSubject string     `json:"conversation_subject"`
	NextStep            string     `json:"next_step"`
	FollowUpAt          *time.Time `json:"follow_up_at"`
	LossReason          string     `json:"loss_reason"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Filters are the supported pipeline list filters.
type Filters struct {
	Stage    string
	Owner    string
	Currency string
	Query    string
}

// ListResult is one bounded page of leads.
type ListResult struct {
	Items   []Lead `json:"items"`
	HasMore bool   `json:"has_more"`
}

// CreateInput is the validated create request for a lead.
type CreateInput struct {
	Title          string     `json:"title"`
	ContactName    string     `json:"contact_name"`
	ContactEmail   string     `json:"contact_email"`
	Company        string     `json:"company"`
	ValueMinor     *int64     `json:"value_minor"`
	Currency       string     `json:"currency"`
	OwnerUserID    string     `json:"owner_user_id"`
	ConversationID string     `json:"conversation_id"`
	Stage          string     `json:"stage"`
	NextStep       string     `json:"next_step"`
	FollowUpAt     *time.Time `json:"follow_up_at"`
	LossReason     string     `json:"loss_reason"`
}

// UpdateInput is a partial lead update with optimistic concurrency metadata.
type UpdateInput struct {
	Title             *string    `json:"title"`
	ContactName       *string    `json:"contact_name"`
	ContactEmail      *string    `json:"contact_email"`
	Company           *string    `json:"company"`
	ValueMinor        *int64     `json:"value_minor"`
	Currency          *string    `json:"currency"`
	Stage             *string    `json:"stage"`
	OwnerUserID       *string    `json:"owner_user_id"`
	NextStep          *string    `json:"next_step"`
	FollowUpAt        *time.Time `json:"follow_up_at"`
	LossReason        *string    `json:"loss_reason"`
	ClearValue        bool       `json:"clear_value"`
	ClearFollowUp     bool       `json:"clear_follow_up"`
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at"`
}

// List validates filters and returns one bounded lead page.
func (s *Service) List(ctx context.Context, org string, filters Filters, limit, offset int) (ListResult, error) {
	filters.Stage = strings.TrimSpace(filters.Stage)
	filters.Owner = strings.TrimSpace(filters.Owner)
	filters.Currency = strings.ToUpper(strings.TrimSpace(filters.Currency))
	filters.Query = strings.TrimSpace(filters.Query)
	if limit < 1 || limit > 200 || offset < 0 || offset > 1_000_000 {
		return ListResult{}, invalid("invalid lead list page")
	}
	if filters.Stage != "" && !stages[filters.Stage] {
		return ListResult{}, invalid("unsupported lead stage")
	}
	if filters.Owner != "" && filters.Owner != "unassigned" && ids.Validate(filters.Owner) != nil {
		return ListResult{}, invalid("invalid lead owner")
	}
	if filters.Currency != "" && !validCurrency(filters.Currency) {
		return ListResult{}, invalid("currency must be a three-letter code")
	}
	if utf8.RuneCountInString(filters.Query) > 160 {
		return ListResult{}, invalid("search text is too long")
	}
	return s.repository.List(ctx, org, filters, limit, offset)
}

// Create validates and records a lead plus its creation event.
func (s *Service) Create(ctx context.Context, org, actor string, in CreateInput) (string, error) {
	if err := in.Normalize(); err != nil {
		return "", err
	}
	return s.repository.Create(ctx, org, actor, in)
}

// Update validates and records a lead change with optimistic concurrency.
func (s *Service) Update(ctx context.Context, org, id, actor string, in UpdateInput) error {
	if err := in.Normalize(); err != nil {
		return err
	}
	return s.repository.Update(ctx, org, id, actor, in)
}

// Get returns one lead from the requested workspace.
func (s *Service) Get(ctx context.Context, org, id string) (Lead, error) {
	return s.repository.Get(ctx, org, id)
}

// Normalize trims and validates a create request.
func (in *CreateInput) Normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.ContactName = strings.TrimSpace(in.ContactName)
	in.ContactEmail = strings.TrimSpace(in.ContactEmail)
	in.Company = strings.TrimSpace(in.Company)
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.OwnerUserID = strings.TrimSpace(in.OwnerUserID)
	in.ConversationID = strings.TrimSpace(in.ConversationID)
	in.NextStep = strings.TrimSpace(in.NextStep)
	in.Stage = strings.TrimSpace(in.Stage)
	in.LossReason = strings.TrimSpace(in.LossReason)
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if utf8.RuneCountInString(in.Title) < 1 || utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.ContactName) > 160 || utf8.RuneCountInString(in.ContactEmail) > 320 || utf8.RuneCountInString(in.Company) > 160 || utf8.RuneCountInString(in.NextStep) > 500 {
		return invalid("check the title, contact details, next step, and three-letter currency")
	}
	if in.ContactEmail != "" {
		address, err := mail.ParseAddress(in.ContactEmail)
		if err != nil || address.Address != in.ContactEmail {
			return invalid("enter a valid contact email address")
		}
	}
	if !validCurrency(in.Currency) {
		return invalid("currency must use three letters such as USD")
	}
	if in.ValueMinor != nil && *in.ValueMinor < 0 {
		return invalid("value cannot be negative")
	}
	if in.Stage == "" {
		in.Stage = "new"
	}
	if !stages[in.Stage] {
		return invalid("unsupported lead stage")
	}
	if in.Stage == "lost" && in.LossReason == "" {
		return invalid("add a reason before creating a lost lead")
	}
	if utf8.RuneCountInString(in.LossReason) > 500 {
		return invalid("loss reason is too long")
	}
	if in.OwnerUserID != "" && ids.Validate(in.OwnerUserID) != nil {
		return invalid("invalid owner id")
	}
	if in.ConversationID != "" && ids.Validate(in.ConversationID) != nil {
		return invalid("invalid conversation id")
	}
	return nil
}

// Normalize trims and validates an update request.
func (in *UpdateInput) Normalize() error {
	if in.Title == nil && in.ContactName == nil && in.ContactEmail == nil && in.Company == nil && in.ValueMinor == nil && in.Currency == nil && in.Stage == nil && in.OwnerUserID == nil && in.NextStep == nil && in.FollowUpAt == nil && in.LossReason == nil && !in.ClearValue && !in.ClearFollowUp {
		return invalid("provide at least one lead field to update")
	}
	if in.OwnerUserID != nil {
		*in.OwnerUserID = strings.TrimSpace(*in.OwnerUserID)
		if *in.OwnerUserID != "" && ids.Validate(*in.OwnerUserID) != nil {
			return invalid("invalid owner id")
		}
	}
	if in.Stage != nil {
		*in.Stage = strings.TrimSpace(*in.Stage)
		if !stages[*in.Stage] {
			return invalid("unsupported lead stage")
		}
	}
	if in.Title != nil {
		*in.Title = strings.TrimSpace(*in.Title)
		if utf8.RuneCountInString(*in.Title) < 1 || utf8.RuneCountInString(*in.Title) > 200 {
			return invalid("lead title must be between 1 and 200 characters")
		}
	}
	if in.ContactName != nil {
		*in.ContactName = strings.TrimSpace(*in.ContactName)
		if utf8.RuneCountInString(*in.ContactName) > 160 {
			return invalid("contact name is too long")
		}
	}
	if in.ContactEmail != nil {
		*in.ContactEmail = strings.TrimSpace(*in.ContactEmail)
		if utf8.RuneCountInString(*in.ContactEmail) > 320 {
			return invalid("contact email is too long")
		}
		if *in.ContactEmail != "" {
			address, err := mail.ParseAddress(*in.ContactEmail)
			if err != nil || address.Address != *in.ContactEmail {
				return invalid("enter a valid contact email address")
			}
		}
	}
	if in.Company != nil {
		*in.Company = strings.TrimSpace(*in.Company)
		if utf8.RuneCountInString(*in.Company) > 160 {
			return invalid("company name is too long")
		}
	}
	if in.NextStep != nil {
		*in.NextStep = strings.TrimSpace(*in.NextStep)
		if utf8.RuneCountInString(*in.NextStep) > 500 {
			return invalid("next step is too long")
		}
	}
	if in.LossReason != nil {
		*in.LossReason = strings.TrimSpace(*in.LossReason)
		if utf8.RuneCountInString(*in.LossReason) > 500 {
			return invalid("loss reason is too long")
		}
	}
	if in.ValueMinor != nil && *in.ValueMinor < 0 {
		return invalid("value cannot be negative")
	}
	if in.Currency != nil {
		*in.Currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
		if !validCurrency(*in.Currency) {
			return invalid("currency must use three letters such as USD")
		}
	}
	return nil
}

func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, char := range value {
		if char < 'A' || char > 'Z' {
			return false
		}
	}
	return true
}

type inputError string

func (e inputError) Error() string        { return string(e) }
func (e inputError) Is(target error) bool { return target == ErrInvalidInput }
func invalid(message string) error        { return inputError(message) }
