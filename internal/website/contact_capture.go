package website

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var ErrContactRequestUnavailable = errors.New("website: contact request is no longer available")
var ErrContactRequestAction = errors.New("website: contact request action must be answer or skip")
var ErrContactCaptureBeforeChat = errors.New("website: contact request must be answered or skipped before chat")

type contactRequestPayload struct {
	Fields              []string             `json:"fields"`
	RequiredFields      []string             `json:"required_fields"`
	QualificationFields []QualificationField `json:"qualification_fields,omitempty"`
}

// ensureContactRequest creates one skippable system card for an offline
// human handoff or a channel configured to request details before chat.
func (s *WebsiteService) ensureContactRequest(ctx context.Context, tx db.Querier, scope WebsiteSessionScope) error {
	if scope.VisitorID == "" {
		return nil
	}
	repo := websiteRepository{}
	status, err := repo.ContactCaptureStatus(ctx, tx, scope)
	if err != nil {
		return fmt.Errorf("website: lock contact capture status: %w", err)
	}
	settings, err := repo.AccountSettings(ctx, tx, scope.AccountID, scope.OrganizationID)
	if err != nil {
		return fmt.Errorf("website: load contact capture setting: %w", err)
	}
	var websiteSettings WebsiteSettings
	if err := json.Unmarshal(settings, &websiteSettings); err != nil {
		return fmt.Errorf("website: decode contact capture setting: %w", err)
	}
	captureMode := websiteSettings.ContactCapture
	if captureMode == "" {
		captureMode = "when_needed"
	}
	if captureMode != "when_needed" && captureMode != "before_chat" {
		return ErrWebsiteWidgetConfig
	}
	websiteSettings.ContactCapture = captureMode
	if err := normalizeWebsiteContactFields(&websiteSettings); err != nil {
		return ErrWebsiteWidgetConfig
	}
	knownIdentity, handoff, err := repo.ContactCaptureFacts(ctx, tx, scope)
	if err != nil {
		return fmt.Errorf("website: inspect handoff for contact capture: %w", err)
	}
	playbookFields := []string(nil)
	requiredFields := []string(nil)
	if captureMode == "before_chat" {
		for _, field := range websiteSettings.ContactFields {
			playbookFields = append(playbookFields, field.Name)
			if field.Required {
				requiredFields = append(requiredFields, field.Name)
			}
		}
	}
	handoffNeeded := captureMode == "when_needed" && handoff
	fields, err := s.captureRule.FieldsForHandoff(ctx, scope.OrganizationID, handoffNeeded, playbookFields, knownIdentity, status != "not_requested")
	if err != nil {
		return fmt.Errorf("website: decide contact capture: %w", err)
	}
	if len(fields) == 0 {
		return nil
	}
	if captureMode == "when_needed" {
		requiredFields = []string{"email"}
	}
	return s.storeContactRequest(ctx, tx, scope, contactRequestPayload{Fields: fields, RequiredFields: requiredFields}, "We will get back to you. Where should we reach you?")
}

func (s *WebsiteService) storeContactRequest(ctx context.Context, tx db.Querier, scope WebsiteSessionScope, request contactRequestPayload, body string) error {
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("website: encode contact request fields: %w", err)
	}
	messageID, err := s.ingest.StoreSystemMessage(ctx, tx, conversations.SystemMessageInput{
		OrganizationID: scope.OrganizationID,
		AccountID:      scope.AccountID,
		ConversationID: scope.ConversationID,
		Kind:           conversations.SystemMessageContactRequest,
		Body:           body,
		Payload:        payload,
	})
	if err != nil {
		return err
	}
	if err := (websiteRepository{}).MarkContactRequest(ctx, tx, scope.VisitorID, messageID); err != nil {
		return fmt.Errorf("website: remember contact request: %w", err)
	}
	return nil
}

// RespondContactRequest answers or skips the one request attached to the
// visitor. The visitor row lock makes the choice durable under retries.
func (s *WebsiteService) RespondContactRequest(ctx context.Context, token, origin, action string, fields contacts.SelfReportedWebsiteFields) error {
	if action != "answer" && action != "skip" {
		return ErrContactRequestAction
	}
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return err
		}
		if scope.VisitorID == "" {
			return ErrContactRequestUnavailable
		}
		record, err := (websiteRepository{}).LoadContactRequest(ctx, tx, scope)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && record.MessageID == "" {
			return ErrContactRequestUnavailable
		}
		if err != nil {
			return fmt.Errorf("website: load pending contact request: %w", err)
		}
		if record.Status == "answered" && action == "answer" || record.Status == "skipped" && action == "skip" {
			return nil
		}
		if record.Status != "requested" {
			return ErrContactRequestUnavailable
		}
		var payload contactRequestPayload
		if err := json.Unmarshal(record.Payload, &payload); err != nil {
			return fmt.Errorf("website: decode stored contact request: %w", err)
		}
		if action == "answer" {
			qualificationFields, err := parseQualificationFields(payload.QualificationFields, fields.QualificationValues)
			if err != nil {
				return err
			}
			fields.QualificationFields = qualificationFields
			for _, field := range qualificationFields {
				var value string
				if err := json.Unmarshal(field.Value, &value); err == nil {
					switch {
					case field.Key == "email" && field.Type == "email":
						fields.Email = value
					case field.Key == "phone" && field.Type == "phone":
						fields.Phone = value
					case field.Key == "name" && field.Type == "text":
						fields.Name = value
					}
				}
			}
			if err := validateRequestedFields(payload.Fields, payload.RequiredFields, fields); err != nil {
				return err
			}
			if _, err := s.contacts.SaveSelfReportedWebsiteFields(ctx, scope.OrganizationID, scope.AccountID, scope.ConversationID, fields); err != nil {
				return err
			}
		}
		status := "skipped"
		if action == "answer" {
			status = "answered"
		}
		if err := (websiteRepository{}).RecordContactResponse(ctx, tx, scope.VisitorID, status); err != nil {
			return fmt.Errorf("website: record contact request response: %w", err)
		}
		return nil
	})
}

func validateRequestedFields(requested, required []string, input contacts.SelfReportedWebsiteFields) error {
	allowed := map[string]bool{}
	for _, field := range requested {
		allowed[field] = true
	}
	if input.Email != "" && !allowed["email"] || input.Phone != "" && !allowed["phone"] || input.Name != "" && !allowed["name"] {
		return ErrContactRequestUnavailable
	}
	values := map[string]string{"email": input.Email, "phone": input.Phone, "name": input.Name}
	for _, field := range input.QualificationFields {
		if len(field.Value) > 0 && string(field.Value) != "null" {
			values[field.Key] = "provided"
		}
	}
	fieldErrors := contacts.FieldErrors{}
	for _, field := range required {
		if values[field] == "" {
			fieldErrors[field] = "This field is required."
		}
	}
	if len(fieldErrors) == 0 && input.Email == "" && input.Phone == "" && input.Name == "" && len(input.QualificationFields) == 0 {
		field := "email"
		if len(requested) > 0 {
			field = requested[0]
		}
		fieldErrors[field] = "Enter at least one detail or skip this request."
	}
	if len(fieldErrors) > 0 {
		return fieldErrors
	}
	return nil
}

func parseQualificationFields(requested []QualificationField, values map[string]json.RawMessage) ([]contacts.SelfReportedField, error) {
	allowed := make(map[string]QualificationField, len(requested))
	for _, field := range requested {
		allowed[field.Key] = field
	}
	fields := make([]contacts.SelfReportedField, 0, len(values))
	for key, value := range values {
		spec, ok := allowed[key]
		if !ok {
			return nil, ErrContactRequestUnavailable
		}
		fields = append(fields, contacts.SelfReportedField{Key: key, Type: spec.Type, Value: value})
	}
	for _, field := range requested {
		if field.Required && len(values[field.Key]) == 0 {
			return nil, contacts.FieldErrors{field.Key: "This field is required."}
		}
	}
	return fields, nil
}

func enforceBeforeChat(ctx context.Context, tx db.Querier, scope WebsiteSessionScope) error {
	settings, err := (websiteRepository{}).AccountSettings(ctx, tx, scope.AccountID, scope.OrganizationID)
	if err != nil {
		return fmt.Errorf("website: load pre-chat contact capture setting: %w", err)
	}
	var configuration WebsiteSettings
	if err := json.Unmarshal(settings, &configuration); err != nil {
		return fmt.Errorf("website: decode pre-chat contact capture setting: %w", err)
	}
	if configuration.ContactCapture == "" {
		configuration.ContactCapture = "when_needed"
	}
	if configuration.ContactCapture != "when_needed" && configuration.ContactCapture != "before_chat" {
		return ErrWebsiteWidgetConfig
	}
	if configuration.ContactCapture == "when_needed" {
		return nil
	}
	if err := normalizeWebsiteContactFields(&configuration); err != nil {
		return ErrWebsiteWidgetConfig
	}
	if scope.VisitorID == "" {
		return ErrContactCaptureBeforeChat
	}
	allowed, err := (websiteRepository{}).PreChatContactAllowed(ctx, tx, scope)
	if err != nil {
		return fmt.Errorf("website: check pre-chat contact request: %w", err)
	}
	if !allowed {
		return ErrContactCaptureBeforeChat
	}
	return nil
}
