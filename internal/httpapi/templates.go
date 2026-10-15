package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	templateNamePattern   = regexp.MustCompile(`^[a-z0-9_]{1,128}$`)
	templateLocalePattern = regexp.MustCompile(`^[a-z]{2,3}_[A-Z]{2}$`)
)

type savedTemplate struct {
	ID                   string `json:"id"`
	AccountID            string `json:"account_id"`
	AccountName          string `json:"account_name"`
	AccountAddress       string `json:"account_address"`
	Label                string `json:"label"`
	ProviderTemplateName string `json:"provider_template_name"`
	Language             string `json:"language"`
	BodyParameterCount   int    `json:"body_parameter_count"`
}

type templateInput struct {
	AccountID            string `json:"account_id"`
	Label                string `json:"label"`
	ProviderTemplateName string `json:"provider_template_name"`
	Language             string `json:"language"`
	BodyParameterCount   int    `json:"body_parameter_count"`
}

func normalizeTemplateInput(in *templateInput) bool {
	in.Label = strings.TrimSpace(in.Label)
	in.ProviderTemplateName = strings.TrimSpace(in.ProviderTemplateName)
	in.Language = strings.TrimSpace(in.Language)
	return ids.Validate(in.AccountID) == nil && in.Label != "" && len(in.Label) <= 120 &&
		templateNamePattern.MatchString(in.ProviderTemplateName) && templateLocalePattern.MatchString(in.Language) &&
		in.BodyParameterCount >= 0 && in.BodyParameterCount <= 20
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request, org string) {
	rows, err := s.q.Query(r.Context(), `SELECT t.id::text,t.account_id::text,a.display_name,a.from_address::text,t.label,t.provider_template_name,t.language,t.body_parameter_count FROM message_templates t JOIN channel_accounts a ON a.id=t.account_id WHERE t.org_id=$1::uuid AND a.org_id=$1::uuid AND a.channel='whatsapp' ORDER BY a.display_name,t.label,t.language`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	out := make([]savedTemplate, 0)
	for rows.Next() {
		var item savedTemplate
		if err = rows.Scan(&item.ID, &item.AccountID, &item.AccountName, &item.AccountAddress, &item.Label, &item.ProviderTemplateName, &item.Language, &item.BodyParameterCount); err != nil {
			s.serverError(w, r, err)
			return
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request, org string) {
	var in templateInput
	if !decodeRequest(w, r, &in, "invalid template") {
		return
	}
	if !normalizeTemplateInput(&in) {
		writeError(w, http.StatusBadRequest, "choose a WhatsApp account and provide a label, approved template name, locale such as en_US, and 0–20 body variables")
		return
	}
	var id string
	err := s.q.QueryRow(r.Context(), `INSERT INTO message_templates(org_id,account_id,label,provider_template_name,language,body_parameter_count) SELECT $1::uuid,a.id,$3,$4,$5,$6 FROM channel_accounts a WHERE a.id=$2::uuid AND a.org_id=$1::uuid AND a.channel='whatsapp' RETURNING id::text`, org, in.AccountID, in.Label, in.ProviderTemplateName, in.Language, in.BodyParameterCount).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "WhatsApp account not found in this workspace")
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "that approved template is already saved for this account")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) updateTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	var in templateInput
	if !decodeRequest(w, r, &in, "invalid template") {
		return
	}
	if !normalizeTemplateInput(&in) {
		writeError(w, http.StatusBadRequest, "choose a WhatsApp account and provide a label, approved template name, locale such as en_US, and 0–20 body variables")
		return
	}
	var updatedID string
	err := s.q.QueryRow(r.Context(), `UPDATE message_templates t SET account_id=a.id,label=$4,provider_template_name=$5,language=$6,body_parameter_count=$7 FROM channel_accounts a WHERE t.id=$1::uuid AND t.org_id=$2::uuid AND a.id=$3::uuid AND a.org_id=$2::uuid AND a.channel='whatsapp' RETURNING t.id::text`, id, org, in.AccountID, in.Label, in.ProviderTemplateName, in.Language, in.BodyParameterCount).Scan(&updatedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "template or WhatsApp account not found in this workspace")
			return
		}
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "that approved template is already saved for this account")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, idResponse{ID: updatedID})
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	result, err := s.q.Exec(r.Context(), `DELETE FROM message_templates WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
