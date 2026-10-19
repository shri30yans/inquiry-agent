package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/templates"
)

type emailReplyTemplate = templates.EmailReply
type emailReplyTemplateInput = templates.EmailReplyInput

func (s *Server) emailReplyTemplates(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.templateService.ListEmailReplies(r.Context(), org)
	if err != nil {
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
	id, err := s.templateService.CreateEmailReply(r.Context(), org, principal(r).UserID, input)
	if errors.Is(err, templates.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "provide a name, a subject up to 998 characters, and a reply up to 10000 characters")
		return
	}
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeError(w, http.StatusNotFound, "workspace not found")
			return
		}
		if errors.Is(err, templates.ErrConflict) {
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
	err := s.templateService.UpdateEmailReply(r.Context(), org, id, input)
	if errors.Is(err, templates.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "provide a name, a subject up to 998 characters, and a reply up to 10000 characters")
		return
	}
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeError(w, http.StatusNotFound, "email reply template not found")
			return
		}
		if errors.Is(err, templates.ErrConflict) {
			writeError(w, http.StatusConflict, "an email reply template already uses that name")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) deleteEmailReplyTemplate(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid template id")
		return
	}
	err := s.templateService.DeleteEmailReply(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, templates.ErrNotFound) {
			writeError(w, http.StatusNotFound, "email reply template not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
