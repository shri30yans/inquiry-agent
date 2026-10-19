package templates

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	ErrNotFound        = errors.New("templates: not found")
	ErrAccountNotFound = errors.New("templates: WhatsApp account not found")
	ErrConflict        = errors.New("templates: duplicate name")
	ErrInvalid         = errors.New("templates: invalid input")
	providerName       = regexp.MustCompile(`^[a-z0-9_]{1,128}$`)
	locale             = regexp.MustCompile(`^[a-z]{2,3}_[A-Z]{2}$`)
)

type EmailReply struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Subject string `json:"subject"`
	Body    string `json:"body_text"`
}

type EmailReplyInput struct {
	Label   string `json:"label"`
	Subject string `json:"subject"`
	Body    string `json:"body_text"`
}

type WhatsApp struct {
	ID                   string `json:"id"`
	AccountID            string `json:"account_id"`
	AccountName          string `json:"account_name"`
	AccountAddress       string `json:"account_address"`
	Label                string `json:"label"`
	ProviderTemplateName string `json:"provider_template_name"`
	Language             string `json:"language"`
	BodyParameterCount   int    `json:"body_parameter_count"`
}

type WhatsAppInput struct {
	AccountID            string `json:"account_id"`
	Label                string `json:"label"`
	ProviderTemplateName string `json:"provider_template_name"`
	Language             string `json:"language"`
	BodyParameterCount   int    `json:"body_parameter_count"`
}

type Repository interface {
	ListEmailReplies(context.Context, string) ([]EmailReply, error)
	CreateEmailReply(context.Context, string, string, EmailReplyInput) (string, error)
	UpdateEmailReply(context.Context, string, string, EmailReplyInput) error
	DeleteEmailReply(context.Context, string, string) error
	ListWhatsApp(context.Context, string) ([]WhatsApp, error)
	CreateWhatsApp(context.Context, string, WhatsAppInput) (string, error)
	UpdateWhatsApp(context.Context, string, string, WhatsAppInput) error
	DeleteWhatsApp(context.Context, string, string) error
}

type Service struct{ repository Repository }

func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("templates: repository is required")
	}
	return &Service{repository: repository}, nil
}

func (s *Service) ListEmailReplies(ctx context.Context, org string) ([]EmailReply, error) {
	return s.repository.ListEmailReplies(ctx, org)
}

func (s *Service) CreateEmailReply(ctx context.Context, org, actor string, input EmailReplyInput) (string, error) {
	var err error
	input, err = NormalizeEmailReplyInput(input)
	if err != nil {
		return "", err
	}
	return s.repository.CreateEmailReply(ctx, org, actor, input)
}

func (s *Service) UpdateEmailReply(ctx context.Context, org, id string, input EmailReplyInput) error {
	var err error
	input, err = NormalizeEmailReplyInput(input)
	if err != nil {
		return err
	}
	return s.repository.UpdateEmailReply(ctx, org, id, input)
}

func NormalizeEmailReplyInput(input EmailReplyInput) (EmailReplyInput, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.Subject = strings.TrimSpace(input.Subject)
	if input.Label == "" || utf8.RuneCountInString(input.Label) > 120 || utf8.RuneCountInString(input.Subject) > 998 || strings.TrimSpace(input.Body) == "" || utf8.RuneCountInString(input.Body) > 10000 {
		return EmailReplyInput{}, ErrInvalid
	}
	return input, nil
}

func (s *Service) DeleteEmailReply(ctx context.Context, org, id string) error {
	return s.repository.DeleteEmailReply(ctx, org, id)
}

func (s *Service) ListWhatsApp(ctx context.Context, org string) ([]WhatsApp, error) {
	return s.repository.ListWhatsApp(ctx, org)
}

func (s *Service) CreateWhatsApp(ctx context.Context, org string, input WhatsAppInput) (string, error) {
	var err error
	input, err = NormalizeWhatsAppInput(input)
	if err != nil {
		return "", err
	}
	return s.repository.CreateWhatsApp(ctx, org, input)
}

func (s *Service) UpdateWhatsApp(ctx context.Context, org, id string, input WhatsAppInput) error {
	var err error
	input, err = NormalizeWhatsAppInput(input)
	if err != nil {
		return err
	}
	return s.repository.UpdateWhatsApp(ctx, org, id, input)
}

func (s *Service) DeleteWhatsApp(ctx context.Context, org, id string) error {
	return s.repository.DeleteWhatsApp(ctx, org, id)
}

func validWhatsAppInput(input WhatsAppInput) bool {
	return ids.Validate(input.AccountID) == nil && input.Label != "" && len(input.Label) <= 120 && providerName.MatchString(input.ProviderTemplateName) && locale.MatchString(input.Language) && input.BodyParameterCount >= 0 && input.BodyParameterCount <= 20
}

func NormalizeWhatsAppInput(input WhatsAppInput) (WhatsAppInput, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.ProviderTemplateName = strings.TrimSpace(input.ProviderTemplateName)
	input.Language = strings.TrimSpace(input.Language)
	if !validWhatsAppInput(input) {
		return WhatsAppInput{}, ErrInvalid
	}
	return input, nil
}
