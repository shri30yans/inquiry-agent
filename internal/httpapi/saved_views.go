package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type savedViewFilters struct {
	Status   string `json:"status,omitempty"`
	Channel  string `json:"channel,omitempty"`
	Assignee string `json:"assignee,omitempty"`
	Unread   bool   `json:"unread,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Query    string `json:"query,omitempty"`
	Stage    string `json:"stage,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Currency string `json:"currency,omitempty"`
}

type savedViewInput struct {
	Scope      string           `json:"scope"`
	Name       string           `json:"name"`
	Visibility string           `json:"visibility"`
	Filters    savedViewFilters `json:"filters"`
}

type savedViewItem struct {
	ID          string           `json:"id"`
	Scope       string           `json:"scope"`
	Name        string           `json:"name"`
	Visibility  string           `json:"visibility"`
	OwnerUserID *string          `json:"owner_user_id"`
	CreatedBy   *string          `json:"created_by"`
	Filters     savedViewFilters `json:"filters"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	CanDelete   bool             `json:"can_delete"`
}

type savedViewsResponse struct {
	Items    []savedViewItem `json:"items"`
	CanShare bool            `json:"can_share"`
}

var currencyCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)

func normalizeSavedView(in *savedViewInput) error {
	in.Scope = strings.TrimSpace(in.Scope)
	in.Name = strings.TrimSpace(in.Name)
	in.Visibility = strings.TrimSpace(in.Visibility)
	if utf8.RuneCountInString(in.Name) < 1 || utf8.RuneCountInString(in.Name) > 100 {
		return errors.New("view name must be 1 to 100 characters")
	}
	if in.Visibility == "" {
		in.Visibility = "personal"
	}
	if in.Visibility != "personal" && in.Visibility != "shared" {
		return errors.New("view visibility must be personal or shared")
	}
	f := &in.Filters
	f.Status = strings.TrimSpace(f.Status)
	f.Channel = strings.TrimSpace(f.Channel)
	f.Assignee = strings.TrimSpace(f.Assignee)
	f.Tag = strings.TrimSpace(f.Tag)
	f.Query = strings.TrimSpace(f.Query)
	f.Stage = strings.TrimSpace(f.Stage)
	f.Owner = strings.TrimSpace(f.Owner)
	f.Currency = strings.ToUpper(strings.TrimSpace(f.Currency))
	if utf8.RuneCountInString(f.Tag) > 40 || utf8.RuneCountInString(f.Query) > 160 {
		return errors.New("tag or search text is too long")
	}
	switch in.Scope {
	case "inbox":
		statuses := map[string]bool{"": true, "all": true, "open": true, "waiting_customer": true, "pending_approval": true, "needs_attention": true, "resolved": true, "archived": true}
		if !statuses[f.Status] {
			return errors.New("unsupported conversation status")
		}
		if f.Channel != "" && f.Channel != "email" && f.Channel != "whatsapp" {
			return errors.New("unsupported conversation channel")
		}
		if f.Assignee != "" && f.Assignee != "unassigned" && ids.Validate(f.Assignee) != nil {
			return errors.New("invalid assignee filter")
		}
		if f.Stage != "" || f.Owner != "" || f.Currency != "" {
			return errors.New("pipeline filters cannot be used in an inbox view")
		}
	case "pipeline":
		stages := map[string]bool{"": true, "new": true, "qualified": true, "proposal": true, "negotiation": true, "won": true, "lost": true}
		if !stages[f.Stage] {
			return errors.New("unsupported pipeline stage")
		}
		if f.Owner != "" && f.Owner != "unassigned" && ids.Validate(f.Owner) != nil {
			return errors.New("invalid pipeline owner filter")
		}
		if f.Currency != "" && !currencyCodePattern.MatchString(f.Currency) {
			return errors.New("currency must be a three-letter code")
		}
		if f.Status != "" || f.Channel != "" || f.Assignee != "" || f.Unread {
			return errors.New("inbox filters cannot be used in a pipeline view")
		}
	case "contacts":
		if f.Status != "" || f.Channel != "" || f.Assignee != "" || f.Unread || f.Stage != "" || f.Owner != "" || f.Currency != "" {
			return errors.New("this filter is not available in a contact view")
		}
		if utf8.RuneCountInString(f.Query) > 120 {
			return errors.New("contact search text is too long")
		}
	default:
		return errors.New("scope must be inbox, pipeline, or contacts")
	}
	return nil
}

func (s *Server) savedViews(w http.ResponseWriter, r *http.Request, org string) {
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scope != "inbox" && scope != "pipeline" && scope != "contacts" {
		writeError(w, 400, "scope must be inbox, pipeline, or contacts")
		return
	}
	rows, err := s.q.Query(r.Context(), `SELECT id::text,scope,name,visibility,owner_user_id::text,created_by::text,filters,created_at,updated_at FROM saved_views WHERE org_id=$1::uuid AND scope=$2 AND (visibility='shared' OR owner_user_id=$3::uuid) ORDER BY visibility,name`, org, scope, principal(r).UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]savedViewItem, 0)
	role, member := principal(r).RoleIn(org)
	for rows.Next() {
		var id, viewScope, name, visibility string
		var owner, createdBy *string
		var filters []byte
		var created, updated time.Time
		if err := rows.Scan(&id, &viewScope, &name, &visibility, &owner, &createdBy, &filters, &created, &updated); err != nil {
			s.serverError(w, r, err)
			return
		}
		var decodedFilters savedViewFilters
		if err := json.Unmarshal(filters, &decodedFilters); err != nil {
			s.serverError(w, r, err)
			return
		}
		canDelete := createdBy != nil && *createdBy == principal(r).UserID || visibility == "shared" && member && role.IsAdmin()
		items = append(items, savedViewItem{ID: id, Scope: viewScope, Name: name, Visibility: visibility, OwnerUserID: owner, CreatedBy: createdBy, Filters: decodedFilters, CreatedAt: created, UpdatedAt: updated, CanDelete: canDelete})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, savedViewsResponse{Items: items, CanShare: member && role.IsAdmin()})
}

func (s *Server) createSavedView(w http.ResponseWriter, r *http.Request, org string) {
	var in savedViewInput
	if !decodeRequest(w, r, &in, "invalid saved view") {
		return
	}
	if err := normalizeSavedView(&in); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	role, _ := principal(r).RoleIn(org)
	if in.Visibility == "shared" && !role.IsAdmin() {
		writeError(w, http.StatusForbidden, "only workspace admins can create shared views")
		return
	}
	filters, err := json.Marshal(in.Filters)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var id string
	err = s.q.QueryRow(r.Context(), `INSERT INTO saved_views(org_id,scope,name,visibility,owner_user_id,created_by,filters) VALUES($1::uuid,$2,$3,$4,CASE WHEN $4='personal' THEN NULLIF($5,'')::uuid ELSE NULL END,NULLIF($5,'')::uuid,$6::jsonb) RETURNING id::text`, org, in.Scope, in.Name, in.Visibility, principal(r).UserID, string(filters)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, 409, "a view with that name already exists in this scope")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, 201, idResponse{ID: id})
}

func (s *Server) deleteSavedView(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid saved view id")
		return
	}
	role, _ := principal(r).RoleIn(org)
	result, err := s.q.Exec(r.Context(), `DELETE FROM saved_views WHERE id=$1::uuid AND org_id=$2::uuid AND (created_by=$3::uuid OR (visibility='shared' AND $4))`, id, org, principal(r).UserID, role.IsAdmin())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, 404, "saved view not found or cannot be deleted by this user")
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}
