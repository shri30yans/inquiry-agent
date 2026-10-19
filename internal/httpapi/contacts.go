package httpapi

import (
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type contactListResponse struct {
	Items     []contacts.Item `json:"items"`
	CanManage bool            `json:"can_manage"`
	HasMore   bool            `json:"has_more"`
}

func (s *Server) contactFields(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.contactService.FieldDefinitions(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createContactField(w http.ResponseWriter, r *http.Request, org string) {
	var input contacts.FieldDefinition
	if !decodeRequest(w, r, &input, "invalid field definition") {
		return
	}
	id, err := s.contactService.CreateFieldDefinition(r.Context(), org, input)
	if err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) setContactLifecycle(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	var input struct {
		Stage string `json:"stage"`
	}
	if !decodeRequest(w, r, &input, "invalid lifecycle stage") {
		return
	}
	if err := s.contactService.SetLifecycle(r.Context(), org, id, input.Stage, principal(r).UserID); err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) contactTimeline(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, 400, "invalid timeline limit")
			return
		}
		limit = n
	}
	var before time.Time
	var beforeID string
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		parts := strings.SplitN(cursor, "|", 2)
		if len(parts) != 2 {
			writeError(w, 400, "invalid timeline cursor")
			return
		}
		parsed, err := time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			writeError(w, 400, "invalid timeline cursor")
			return
		}
		before, beforeID = parsed, parts[1]
	}
	page, err := s.contactService.Timeline(r.Context(), org, id, before, beforeID, limit)
	if err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, 200, page)
}

func (s *Server) importContacts(w http.ResponseWriter, r *http.Request, org string) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, 413, "CSV import exceeds 1 MiB")
		return
	}
	result, err := s.contactService.ImportCSV(r.Context(), org, r.URL.Query().Get("import_id"), body)
	if err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) exportContacts(w http.ResponseWriter, r *http.Request, org string) {
	rows, err := s.contactService.ExportCSV(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="contacts.csv"`)
	writer := csv.NewWriter(w)
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return
		}
	}
	writer.Flush()
}

func (s *Server) mergeContacts(w http.ResponseWriter, r *http.Request, org, sourceID string) {
	if ids.Validate(sourceID) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	var input struct {
		TargetID string `json:"target_contact_id"`
		Reason   string `json:"reason"`
	}
	if !decodeRequest(w, r, &input, "invalid merge") {
		return
	}
	if err := s.contactService.Merge(r.Context(), org, sourceID, input.TargetID, principal(r).UserID, input.Reason); err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}

type contactDetailResponse struct {
	contacts.Detail
	CanManage bool `json:"can_manage"`
}

func (s *Server) contacts(w http.ResponseWriter, r *http.Request, org string) {
	limit, offset, ok := pageRequest(w, r, 100, 200)
	if !ok {
		return
	}
	result, err := s.contactService.List(r.Context(), org, r.URL.Query().Get("q"), limit, offset)
	if err != nil {
		if errors.Is(err, contacts.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.serverError(w, r, err)
		return
	}
	role, member := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, contactListResponse{
		Items: result.Items, HasMore: result.HasMore,
		CanManage: member && role.Allows(identity.ActionContactsManage),
	})
}

func (s *Server) createContact(w http.ResponseWriter, r *http.Request, org string) {
	var input contacts.Input
	if !decodeRequest(w, r, &input, "invalid contact") {
		return
	}
	id, err := s.contactService.Create(r.Context(), org, input)
	if err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) updateContact(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	var input contacts.Input
	if !decodeRequest(w, r, &input, "invalid contact") {
		return
	}
	if err := s.contactService.Update(r.Context(), org, id, input); err != nil {
		s.writeContactError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) contact(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact id")
		return
	}
	item, err := s.contactService.Get(r.Context(), org, id)
	if err != nil {
		s.writeContactError(w, r, err)
		return
	}
	role, member := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, contactDetailResponse{
		Detail: item, CanManage: member && role.Allows(identity.ActionContactsManage),
	})
}

func (s *Server) writeContactError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, contacts.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, contacts.ErrDuplicateIdentity):
		writeError(w, http.StatusConflict, "that email or phone number already belongs to a contact in this workspace")
	case errors.Is(err, contacts.ErrNotFound):
		writeError(w, http.StatusNotFound, "contact not found")
	case errors.Is(err, contacts.ErrImportConflict):
		writeError(w, http.StatusConflict, "import_id was already used with different CSV content")
	case errors.Is(err, contacts.ErrAlreadyMerged):
		writeError(w, http.StatusConflict, "source contact has already been merged")
	default:
		s.serverError(w, r, err)
	}
}
