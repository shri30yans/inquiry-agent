package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type emailReplyTemplate struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Subject string `json:"subject"`
	Body    string `json:"body_text"`
}

type emailReplyTemplateInput struct {
	Label   string `json:"label"`
	Subject string `json:"subject"`
	Body    string `json:"body_text"`
}

func (s *Server) emailReplyTemplates(w http.ResponseWriter, r *http.Request, org string) {
	rows, err := s.q.Query(r.Context(), `SELECT id::text,label::text,subject,body_text FROM email_reply_templates WHERE org_id=$1::uuid ORDER BY label`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]emailReplyTemplate, 0)
	for rows.Next() {
		var item emailReplyTemplate
		if err = rows.Scan(&item.ID, &item.Label, &item.Subject, &item.Body); err != nil {
			s.serverError(w, r, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createEmailReplyTemplate(w http.ResponseWriter, r *http.Request, org string) {
	var input emailReplyTemplateInput
	if !decodeRequest(w, r, &input, "invalid email reply template") {
		return
	}
	if !normalizeEmailReplyTemplateInput(&input) {
		writeError(w, http.StatusBadRequest, "provide a name, a subject up to 998 characters, and a reply up to 10000 characters")
		return
	}
	var id string
	err := s.q.QueryRow(r.Context(), `INSERT INTO email_reply_templates(org_id,label,subject,body_text,created_by) VALUES($1::uuid,$2,$3,$4,NULLIF($5,'')::uuid) RETURNING id::text`, org, input.Label, input.Subject, input.Body, principal(r).UserID).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workspace not found")
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "an email reply template already uses that name")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) updateEmailReplyTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	var input emailReplyTemplateInput
	if !decodeRequest(w, r, &input, "invalid email reply template") {
		return
	}
	if !normalizeEmailReplyTemplateInput(&input) {
		writeError(w, http.StatusBadRequest, "provide a name, a subject up to 998 characters, and a reply up to 10000 characters")
		return
	}
	var updatedID string
	err := s.q.QueryRow(r.Context(), `UPDATE email_reply_templates SET label=$3,subject=$4,body_text=$5 WHERE id=$1::uuid AND org_id=$2::uuid RETURNING id::text`, id, org, input.Label, input.Subject, input.Body).Scan(&updatedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "email reply template not found")
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "an email reply template already uses that name")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func normalizeEmailReplyTemplateInput(input *emailReplyTemplateInput) bool {
	input.Label = strings.TrimSpace(input.Label)
	input.Subject = strings.TrimSpace(input.Subject)
	return input.Label != "" && utf8.RuneCountInString(input.Label) <= 120 && utf8.RuneCountInString(input.Subject) <= 998 && strings.TrimSpace(input.Body) != "" && utf8.RuneCountInString(input.Body) <= 10000
}

func (s *Server) deleteEmailReplyTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	result, err := s.q.Exec(r.Context(), `DELETE FROM email_reply_templates WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "email reply template not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
