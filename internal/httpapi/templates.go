package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/templates"
)

type savedTemplate = templates.WhatsApp
type templateInput = templates.WhatsAppInput

func (s *Server) templates(w http.ResponseWriter, r *http.Request, org string) {
	out, err := s.templateService.ListWhatsApp(r.Context(), org)
	if err != nil {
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
	id, err := s.templateService.CreateWhatsApp(r.Context(), org, in)
	if errors.Is(err, templates.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "choose a WhatsApp account and provide a label, approved template name, locale such as en_US, and 0–20 body variables")
		return
	}
	if err != nil {
		if errors.Is(err, templates.ErrAccountNotFound) {
			writeError(w, http.StatusNotFound, "WhatsApp account not found in this workspace")
			return
		}
		if errors.Is(err, templates.ErrConflict) {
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
	err := s.templateService.UpdateWhatsApp(r.Context(), org, id, in)
	if errors.Is(err, templates.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "choose a WhatsApp account and provide a label, approved template name, locale such as en_US, and 0–20 body variables")
		return
	}
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeError(w, http.StatusNotFound, "template or WhatsApp account not found in this workspace")
			return
		}
		if errors.Is(err, templates.ErrConflict) {
			writeError(w, http.StatusConflict, "that approved template is already saved for this account")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, idResponse{ID: id})
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	err := s.templateService.DeleteWhatsApp(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeError(w, http.StatusNotFound, "template not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
