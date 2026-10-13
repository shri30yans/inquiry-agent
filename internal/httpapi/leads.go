package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var leadStages = map[string]bool{"new": true, "qualified": true, "proposal": true, "negotiation": true, "won": true, "lost": true}
var errLeadLossReasonRequired = errors.New("add a reason before marking a lead lost")
var errLeadOwnerUnavailable = errors.New("lead owner must be an active workspace member")
var errLeadChangedElsewhere = errors.New("this lead changed in another session; refresh the pipeline before saving")

type businessLead struct {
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

type leadEventDetails struct {
	FromStage     string   `json:"from_stage,omitempty"`
	ToStage       string   `json:"to_stage,omitempty"`
	FromOwner     string   `json:"from_owner,omitempty"`
	ToOwner       string   `json:"to_owner,omitempty"`
	ChangedFields []string `json:"changed_fields,omitempty"`
}

const leadSelect = `SELECT l.id::text,l.title,l.contact_name,l.contact_email::text,l.company,l.value_minor,l.currency,l.stage,l.owner_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),l.conversation_id::text,COALESCE(c.subject,''),l.next_step,l.follow_up_at,l.loss_reason,l.created_at,l.updated_at FROM leads l LEFT JOIN users u ON u.id=l.owner_user_id LEFT JOIN conversations c ON c.id=l.conversation_id AND c.org_id=l.org_id`

func (s *Server) leads(w http.ResponseWriter, r *http.Request, org string) {
	stage, owner, currency, query := strings.TrimSpace(r.URL.Query().Get("stage")), strings.TrimSpace(r.URL.Query().Get("owner")), strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("currency"))), strings.TrimSpace(r.URL.Query().Get("q"))
	if stage != "" && !leadStages[stage] {
		writeError(w, 400, "unsupported lead stage")
		return
	}
	if owner != "" && owner != "unassigned" && ids.Validate(owner) != nil {
		writeError(w, 400, "invalid lead owner")
		return
	}
	if currency != "" && !currencyCodePattern.MatchString(currency) {
		writeError(w, 400, "currency must be a three-letter code")
		return
	}
	if utf8.RuneCountInString(query) > 160 {
		writeError(w, 400, "search text is too long")
		return
	}
	rows, err := s.q.Query(r.Context(), leadSelect+` WHERE l.org_id=$1::uuid AND ($2='' OR l.stage=$2) AND ($3='' OR ($3='unassigned' AND l.owner_user_id IS NULL) OR l.owner_user_id=CASE WHEN $3 IN ('','unassigned') THEN NULL ELSE $3::uuid END) AND ($4='' OR l.currency=$4) AND ($5='' OR l.title ILIKE '%'||$5||'%' OR l.contact_name ILIKE '%'||$5||'%' OR l.contact_email ILIKE '%'||$5||'%' OR l.company ILIKE '%'||$5||'%') ORDER BY CASE WHEN l.stage IN ('won','lost') THEN 1 ELSE 0 END,l.follow_up_at NULLS LAST,l.updated_at DESC,l.id`, org, stage, owner, currency, query)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]businessLead, 0)
	for rows.Next() {
		var item businessLead
		if err := scanLead(rows, &item); err != nil {
			s.serverError(w, r, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func scanLead(row interface{ Scan(...any) error }, item *businessLead) error {
	return row.Scan(&item.ID, &item.Title, &item.ContactName, &item.ContactEmail, &item.Company, &item.ValueMinor, &item.Currency, &item.Stage, &item.OwnerUserID, &item.OwnerName, &item.ConversationID, &item.ConversationSubject, &item.NextStep, &item.FollowUpAt, &item.LossReason, &item.CreatedAt, &item.UpdatedAt)
}

type createLeadInput struct {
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

func (in *createLeadInput) normalize() error {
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
	if len(in.Title) < 1 || len(in.Title) > 200 || len(in.ContactName) > 160 || len(in.ContactEmail) > 320 || len(in.Company) > 160 || len(in.NextStep) > 500 || len(in.Currency) != 3 {
		return errors.New("check the title, contact details, next step, and three-letter currency")
	}
	if in.ContactEmail != "" {
		address, err := mail.ParseAddress(in.ContactEmail)
		if err != nil || address.Address != in.ContactEmail {
			return errors.New("enter a valid contact email address")
		}
	}
	for _, char := range in.Currency {
		if char < 'A' || char > 'Z' {
			return errors.New("currency must use three letters such as USD")
		}
	}
	if in.ValueMinor != nil && *in.ValueMinor < 0 {
		return errors.New("value cannot be negative")
	}
	if in.Stage == "" {
		in.Stage = "new"
	}
	if !leadStages[in.Stage] {
		return errors.New("unsupported lead stage")
	}
	if in.Stage == "lost" && in.LossReason == "" {
		return errors.New("add a reason before creating a lost lead")
	}
	if len(in.LossReason) > 500 {
		return errors.New("loss reason is too long")
	}
	if in.OwnerUserID != "" && ids.Validate(in.OwnerUserID) != nil {
		return errors.New("invalid owner id")
	}
	if in.ConversationID != "" && ids.Validate(in.ConversationID) != nil {
		return errors.New("invalid conversation id")
	}
	return nil
}

func (s *Server) createLead(w http.ResponseWriter, r *http.Request, org string) {
	var in createLeadInput
	if !decodeRequest(w, r, &in, "invalid lead") {
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.validateLeadOwner(w, r, org, in.OwnerUserID) {
		return
	}
	var leadID string
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		if err := lockLeadOwner(ctx, tx, org, in.OwnerUserID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO leads(org_id,title,contact_name,contact_email,company,value_minor,currency,owner_user_id,conversation_id,stage,next_step,follow_up_at,loss_reason,closed_at,created_by) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,NULLIF($9,'')::uuid,$10,$11,$12,$13,CASE WHEN $10 IN ('won','lost') THEN now() ELSE NULL END,NULLIF($14,'')::uuid) RETURNING id::text`, org, in.Title, in.ContactName, in.ContactEmail, in.Company, in.ValueMinor, in.Currency, in.OwnerUserID, in.ConversationID, in.Stage, in.NextStep, in.FollowUpAt, in.LossReason, principal(r).UserID).Scan(&leadID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'created',$4::jsonb)`, org, leadID, principal(r).UserID, `{"stage":"`+in.Stage+`"}`)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errLeadOwnerUnavailable) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "an active lead is already linked to this conversation")
			return
		}
		if errors.As(err, &postgresError) && postgresError.Code == "23503" {
			writeError(w, http.StatusUnprocessableEntity, "the conversation is not available in this workspace")
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.writeLead(w, r, org, leadID, http.StatusCreated)
}

func (s *Server) validateLeadOwner(w http.ResponseWriter, r *http.Request, org, userID string) bool {
	if userID == "" {
		return true
	}
	var active bool
	if err := s.q.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, userID).Scan(&active); err != nil {
		s.serverError(w, r, err)
		return false
	}
	if !active {
		writeError(w, http.StatusUnprocessableEntity, "lead owner must be an active workspace member")
		return false
	}
	return true
}

func lockLeadOwner(ctx context.Context, tx db.Querier, org, userID string) error {
	if userID == "" {
		return nil
	}
	var lockedID string
	err := tx.QueryRow(ctx, `SELECT m.user_id::text FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active' FOR UPDATE OF m,u`, org, userID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLeadOwnerUnavailable
	}
	return err
}

type updateLeadInput struct {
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

func (s *Server) updateLead(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid lead id")
		return
	}
	var in updateLeadInput
	if !decodeRequest(w, r, &in, "invalid lead update") {
		return
	}
	if in.Title == nil && in.ContactName == nil && in.ContactEmail == nil && in.Company == nil && in.ValueMinor == nil && in.Currency == nil && in.Stage == nil && in.OwnerUserID == nil && in.NextStep == nil && in.FollowUpAt == nil && in.LossReason == nil && !in.ClearValue && !in.ClearFollowUp {
		writeError(w, http.StatusBadRequest, "provide at least one lead field to update")
		return
	}
	if in.OwnerUserID != nil {
		*in.OwnerUserID = strings.TrimSpace(*in.OwnerUserID)
		if *in.OwnerUserID != "" && ids.Validate(*in.OwnerUserID) != nil {
			writeError(w, http.StatusBadRequest, "invalid owner id")
			return
		}
		if !s.validateLeadOwner(w, r, org, *in.OwnerUserID) {
			return
		}
	}
	if in.Stage != nil {
		*in.Stage = strings.TrimSpace(*in.Stage)
		if !leadStages[*in.Stage] {
			writeError(w, http.StatusBadRequest, "unsupported lead stage")
			return
		}
	}
	if in.Title != nil {
		*in.Title = strings.TrimSpace(*in.Title)
		if len(*in.Title) < 1 || len(*in.Title) > 200 {
			writeError(w, http.StatusBadRequest, "lead title must be between 1 and 200 characters")
			return
		}
	}
	if in.ContactName != nil {
		*in.ContactName = strings.TrimSpace(*in.ContactName)
		if len(*in.ContactName) > 160 {
			writeError(w, 400, "contact name is too long")
			return
		}
	}
	if in.ContactEmail != nil {
		*in.ContactEmail = strings.TrimSpace(*in.ContactEmail)
		if len(*in.ContactEmail) > 320 {
			writeError(w, 400, "contact email is too long")
			return
		}
		if *in.ContactEmail != "" {
			address, err := mail.ParseAddress(*in.ContactEmail)
			if err != nil || address.Address != *in.ContactEmail {
				writeError(w, 400, "enter a valid contact email address")
				return
			}
		}
	}
	if in.Company != nil {
		*in.Company = strings.TrimSpace(*in.Company)
		if len(*in.Company) > 160 {
			writeError(w, 400, "company name is too long")
			return
		}
	}
	if in.NextStep != nil {
		*in.NextStep = strings.TrimSpace(*in.NextStep)
		if len(*in.NextStep) > 500 {
			writeError(w, 400, "next step is too long")
			return
		}
	}
	if in.LossReason != nil {
		*in.LossReason = strings.TrimSpace(*in.LossReason)
		if len(*in.LossReason) > 500 {
			writeError(w, 400, "loss reason is too long")
			return
		}
	}
	if in.ValueMinor != nil && *in.ValueMinor < 0 {
		writeError(w, 400, "value cannot be negative")
		return
	}
	if in.Currency != nil {
		*in.Currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
		if len(*in.Currency) != 3 {
			writeError(w, 400, "currency must use three letters such as USD")
			return
		}
		for _, c := range *in.Currency {
			if c < 'A' || c > 'Z' {
				writeError(w, 400, "currency must use three letters such as USD")
				return
			}
		}
	}
	var eventKind string
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var oldStage, oldOwner string
		var oldUpdatedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT stage,COALESCE(owner_user_id::text,''),updated_at FROM leads WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&oldStage, &oldOwner, &oldUpdatedAt); err != nil {
			return err
		}
		if in.ExpectedUpdatedAt != nil && !in.ExpectedUpdatedAt.Equal(oldUpdatedAt) {
			return errLeadChangedElsewhere
		}
		if in.OwnerUserID != nil {
			if err := lockLeadOwner(ctx, tx, org, *in.OwnerUserID); err != nil {
				return err
			}
		}
		newStage := oldStage
		if in.Stage != nil {
			newStage = *in.Stage
		}
		lossReason := ""
		if in.LossReason != nil {
			lossReason = *in.LossReason
		}
		if newStage == "lost" && lossReason == "" {
			if err := tx.QueryRow(ctx, `SELECT loss_reason FROM leads WHERE id=$1::uuid AND org_id=$2::uuid`, id, org).Scan(&lossReason); err != nil {
				return err
			}
			if strings.TrimSpace(lossReason) == "" {
				return errLeadLossReasonRequired
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE leads SET title=COALESCE($3,title),contact_name=COALESCE($4,contact_name),contact_email=COALESCE($5,contact_email),company=COALESCE($6,company),value_minor=CASE WHEN $16 THEN NULL ELSE COALESCE($7,value_minor) END,currency=COALESCE($8,currency),stage=$9,owner_user_id=CASE WHEN $10 THEN NULLIF($11,'')::uuid ELSE owner_user_id END,next_step=COALESCE($12,next_step),follow_up_at=CASE WHEN $17 THEN NULL ELSE COALESCE($13,follow_up_at) END,loss_reason=CASE WHEN $14 THEN $15 ELSE loss_reason END,closed_at=CASE WHEN $9 IN ('won','lost') THEN COALESCE(closed_at,now()) ELSE NULL END WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, in.Title, in.ContactName, in.ContactEmail, in.Company, in.ValueMinor, in.Currency, newStage, in.OwnerUserID != nil, deref(in.OwnerUserID), in.NextStep, in.FollowUpAt, in.LossReason != nil, lossReason, in.ClearValue, in.ClearFollowUp); err != nil {
			return err
		}
		details := leadEventDetails{}
		eventFromStage, eventToStage := "", ""
		if newStage != oldStage {
			eventFromStage, eventToStage = oldStage, newStage
			details.FromStage, details.ToStage = oldStage, newStage
			eventKind = "stage_changed"
		}
		newOwner := oldOwner
		if in.OwnerUserID != nil {
			newOwner = *in.OwnerUserID
		}
		if newOwner != oldOwner {
			details.FromOwner, details.ToOwner = oldOwner, *in.OwnerUserID
			if eventKind == "" {
				eventKind = "owner_changed"
			}
		}
		changedFields := make([]string, 0, 8)
		if in.Title != nil {
			changedFields = append(changedFields, "title")
		}
		if in.ContactName != nil {
			changedFields = append(changedFields, "contact_name")
		}
		if in.ContactEmail != nil {
			changedFields = append(changedFields, "contact_email")
		}
		if in.Company != nil {
			changedFields = append(changedFields, "company")
		}
		if in.ValueMinor != nil {
			changedFields = append(changedFields, "value")
		}
		if in.Currency != nil {
			changedFields = append(changedFields, "currency")
		}
		if in.NextStep != nil {
			changedFields = append(changedFields, "next_step")
		}
		if in.FollowUpAt != nil {
			changedFields = append(changedFields, "follow_up_at")
		}
		if in.LossReason != nil {
			changedFields = append(changedFields, "loss_reason")
		}
		if in.ClearValue {
			changedFields = append(changedFields, "value")
		}
		if in.ClearFollowUp {
			changedFields = append(changedFields, "follow_up_at")
		}
		if len(changedFields) > 0 {
			details.ChangedFields = changedFields
		}
		if eventKind == "" {
			eventKind = "details_changed"
		}
		body, marshalErr := json.Marshal(details)
		if marshalErr != nil {
			return marshalErr
		}
		_, err := tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,from_stage,to_stage,details) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4,NULLIF($5,'')::text,NULLIF($6,'')::text,$7::jsonb)`, org, id, principal(r).UserID, eventKind, eventFromStage, eventToStage, string(body))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "lead not found")
		return
	}
	if err != nil {
		if errors.Is(err, errLeadChangedElsewhere) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, errLeadOwnerUnavailable) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if errors.Is(err, errLeadLossReasonRequired) {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.writeLead(w, r, org, id, http.StatusOK)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *Server) writeLead(w http.ResponseWriter, r *http.Request, org, id string, status int) {
	var item businessLead
	if err := scanLead(s.q.QueryRow(r.Context(), leadSelect+` WHERE l.org_id=$1::uuid AND l.id=$2::uuid`, org, id), &item); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "lead not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, status, item)
}
