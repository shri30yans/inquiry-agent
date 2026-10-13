package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type contactInput struct {
	DisplayName  string                     `json:"display_name"`
	Company      string                     `json:"company"`
	Notes        string                     `json:"notes"`
	Tags         []string                   `json:"tags"`
	CustomFields map[string]json.RawMessage `json:"custom_fields"`
	Email        string                     `json:"email"`
	Phone        string                     `json:"phone"`
}

type contactIdentity struct {
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	Channel    string `json:"channel"`
	VerifiedBy string `json:"verified_by"`
}

type contactListItem struct {
	ID                string                     `json:"id"`
	DisplayName       string                     `json:"display_name"`
	Company           string                     `json:"company"`
	Notes             string                     `json:"notes"`
	Tags              []string                   `json:"tags"`
	CustomFields      map[string]json.RawMessage `json:"custom_fields"`
	ConversationCount int                        `json:"conversation_count"`
	LastActiveAt      *time.Time                 `json:"last_active_at"`
	UpdatedAt         time.Time                  `json:"updated_at"`
}

type contactConversation struct {
	ID            string     `json:"id"`
	Channel       string     `json:"channel"`
	Subject       string     `json:"subject"`
	Status        string     `json:"status"`
	LastMessageAt *time.Time `json:"last_message_at"`
	Preview       string     `json:"preview"`
}

type contactListResponse struct {
	Items     []contactListItem `json:"items"`
	CanManage bool              `json:"can_manage"`
}

type contactDetailResponse struct {
	ID            string                     `json:"id"`
	DisplayName   string                     `json:"display_name"`
	Company       string                     `json:"company"`
	Notes         string                     `json:"notes"`
	Tags          []string                   `json:"tags"`
	CustomFields  map[string]json.RawMessage `json:"custom_fields"`
	Identities    []contactIdentity          `json:"identities"`
	Conversations []contactConversation      `json:"conversations"`
	CreatedAt     time.Time                  `json:"created_at"`
	UpdatedAt     time.Time                  `json:"updated_at"`
	CanManage     bool                       `json:"can_manage"`
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func normalizeContact(in *contactInput, includeIdentities bool) error {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Company = strings.TrimSpace(in.Company)
	in.Notes = strings.TrimSpace(in.Notes)
	in.Email = strings.TrimSpace(in.Email)
	in.Phone = strings.TrimSpace(in.Phone)
	if utf8.RuneCountInString(in.DisplayName) > 160 || utf8.RuneCountInString(in.Company) > 160 || utf8.RuneCountInString(in.Notes) > 5000 {
		return errors.New("name, company, or notes exceed their length limit")
	}
	if in.DisplayName == "" && in.Company == "" {
		return errors.New("add a contact name or company")
	}
	if len(in.Tags) > 40 {
		return errors.New("a contact can have at most 40 tags")
	}
	tags := make([]string, 0, len(in.Tags))
	seen := map[string]bool{}
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > 40 {
			return errors.New("each tag must be 40 characters or fewer")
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
		return errors.New("a contact can have at most 30 custom fields")
	}
	for key := range in.CustomFields {
		if strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > 64 {
			return errors.New("custom field names must be 1 to 64 characters")
		}
	}
	customJSON, err := json.Marshal(in.CustomFields)
	if err != nil || len(customJSON) > 16000 {
		return errors.New("custom fields must be valid JSON smaller than 16 KB")
	}
	if includeIdentities {
		if in.Email != "" {
			address, err := mail.ParseAddress(in.Email)
			if err != nil || address.Address != in.Email {
				return errors.New("enter a valid email address")
			}
			in.Email = strings.ToLower(address.Address)
		}
		if in.Phone != "" && !phonePattern.MatchString(in.Phone) {
			return errors.New("phone must use international format, such as +14155552671")
		}
	}
	return nil
}

func (s *Server) contacts(w http.ResponseWriter, r *http.Request, org string) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > 120 {
		writeError(w, 400, "search is too long")
		return
	}
	rows, err := s.q.Query(r.Context(), `SELECT c.id::text,c.display_name,c.company,c.notes,c.tags,c.custom_fields,COUNT(DISTINCT v.id)::int,MAX(m.sent_at),c.updated_at FROM customers c LEFT JOIN conversations v ON v.org_id=c.org_id AND v.customer_id=c.id LEFT JOIN messages m ON m.org_id=v.org_id AND m.conversation_id=v.id WHERE c.org_id=$1::uuid AND c.status='active' AND c.merged_into IS NULL AND ($2='' OR c.display_name ILIKE '%'||$2||'%' OR c.company ILIKE '%'||$2||'%' OR EXISTS(SELECT 1 FROM customer_identities i WHERE i.customer_id=c.id AND i.org_id=c.org_id AND i.value ILIKE '%'||$2||'%') OR EXISTS(SELECT 1 FROM unnest(c.tags) tag WHERE tag ILIKE '%'||$2||'%')) GROUP BY c.id ORDER BY c.updated_at DESC LIMIT 200`, org, query)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]contactListItem, 0)
	for rows.Next() {
		var id, name, company, notes string
		var tags []string
		var custom []byte
		var count int
		var last *time.Time
		var updated time.Time
		if err := rows.Scan(&id, &name, &company, &notes, &tags, &custom, &count, &last, &updated); err != nil {
			s.serverError(w, r, err)
			return
		}
		fields, err := decodeCustomFields(custom)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		items = append(items, contactListItem{ID: id, DisplayName: name, Company: company, Notes: notes, Tags: tags, CustomFields: fields, ConversationCount: count, LastActiveAt: last, UpdatedAt: updated})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	role, ok := principal(r).RoleIn(org)
	writeJSON(w, 200, contactListResponse{Items: items, CanManage: ok && role.IsAdmin()})
}

func (s *Server) createContact(w http.ResponseWriter, r *http.Request, org string) {
	var in contactInput
	if !decodeRequest(w, r, &in, "invalid contact") {
		return
	}
	if err := normalizeContact(&in, true); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	fields, err := json.Marshal(in.CustomFields)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var id string
	err = s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO customers(org_id,display_name,company,notes,source_channel,tags,custom_fields) VALUES($1::uuid,$2,$3,$4,'manual',$5,$6::jsonb) RETURNING id::text`, org, in.DisplayName, in.Company, in.Notes, in.Tags, string(fields)).Scan(&id); err != nil {
			return err
		}
		for _, item := range []struct{ kind, value string }{{"email", in.Email}, {"phone", in.Phone}} {
			if item.value == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,$3,$4,$4,'manual','user',now())`, org, id, item.kind, item.value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, 409, "that email or phone number already belongs to a contact in this workspace")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, 201, idResponse{ID: id})
}

func (s *Server) updateContact(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid contact id")
		return
	}
	var in contactInput
	if !decodeRequest(w, r, &in, "invalid contact") {
		return
	}
	if err := normalizeContact(&in, false); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	fields, err := json.Marshal(in.CustomFields)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	result, err := s.q.Exec(r.Context(), `UPDATE customers SET display_name=$3,company=$4,notes=$5,tags=$6,custom_fields=$7::jsonb WHERE id=$1::uuid AND org_id=$2::uuid AND status='active' AND merged_into IS NULL`, id, org, in.DisplayName, in.Company, in.Notes, in.Tags, string(fields))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, 404, "contact not found")
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}

func (s *Server) contact(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid contact id")
		return
	}
	var item struct {
		ID, Name, Company, Notes string
		Tags                     []string
		Custom                   []byte
		Created                  time.Time
		Updated                  time.Time
	}
	if err := s.q.QueryRow(r.Context(), `SELECT id::text,display_name,company,notes,tags,custom_fields,created_at,updated_at FROM customers WHERE id=$1::uuid AND org_id=$2::uuid AND status='active' AND merged_into IS NULL`, id, org).Scan(&item.ID, &item.Name, &item.Company, &item.Notes, &item.Tags, &item.Custom, &item.Created, &item.Updated); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "contact not found")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	identities := make([]contactIdentity, 0)
	rows, err := s.q.Query(r.Context(), `SELECT kind,value,COALESCE(channel,''),verified_by FROM customer_identities WHERE customer_id=$1::uuid AND org_id=$2::uuid ORDER BY kind,value`, id, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for rows.Next() {
		var identity contactIdentity
		if err := rows.Scan(&identity.Kind, &identity.Value, &identity.Channel, &identity.VerifiedBy); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		identities = append(identities, identity)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	conversations := make([]contactConversation, 0)
	rows, err = s.q.Query(r.Context(), `SELECT v.id::text,v.channel,v.subject,v.status,v.last_message_at,COALESCE((SELECT m.body_text FROM messages m WHERE m.conversation_id=v.id AND m.org_id=v.org_id ORDER BY m.sent_at DESC LIMIT 1),'') FROM conversations v WHERE v.org_id=$1::uuid AND v.customer_id=$2::uuid ORDER BY v.last_message_at DESC NULLS LAST LIMIT 100`, org, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for rows.Next() {
		var conversationID, channel, subject, status, preview string
		var last *time.Time
		if err := rows.Scan(&conversationID, &channel, &subject, &status, &last, &preview); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		conversations = append(conversations, contactConversation{ID: conversationID, Channel: channel, Subject: subject, Status: status, LastMessageAt: last, Preview: preview})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	custom, err := decodeCustomFields(item.Custom)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	role, ok := principal(r).RoleIn(org)
	writeJSON(w, 200, contactDetailResponse{ID: item.ID, DisplayName: item.Name, Company: item.Company, Notes: item.Notes, Tags: item.Tags, CustomFields: custom, Identities: identities, Conversations: conversations, CreatedAt: item.Created, UpdatedAt: item.Updated, CanManage: ok && role.IsAdmin()})
}

func decodeCustomFields(raw []byte) (map[string]json.RawMessage, error) {
	fields := make(map[string]json.RawMessage)
	if len(raw) == 0 {
		return fields, nil
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}
