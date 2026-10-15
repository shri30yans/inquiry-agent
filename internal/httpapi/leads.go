package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) leads(w http.ResponseWriter, r *http.Request, org string) {
	limit, offset, ok := pageRequest(w, r, 100, 200)
	if !ok {
		return
	}
	filters := leads.Filters{
		Stage: r.URL.Query().Get("stage"), Owner: r.URL.Query().Get("owner"),
		Currency: r.URL.Query().Get("currency"), Query: r.URL.Query().Get("q"),
	}
	result, err := s.leadService.List(r.Context(), org, filters, limit, offset)
	if err != nil {
		s.writeLeadError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) createLead(w http.ResponseWriter, r *http.Request, org string) {
	var input leads.CreateInput
	if !decodeRequest(w, r, &input, "invalid lead") {
		return
	}
	id, err := s.leadService.Create(r.Context(), org, principal(r).UserID, input)
	if err != nil {
		s.writeLeadError(w, r, err)
		return
	}
	s.writeLead(w, r, org, id, http.StatusCreated)
}

func (s *Server) updateLead(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid lead id")
		return
	}
	var input leads.UpdateInput
	if !decodeRequest(w, r, &input, "invalid lead update") {
		return
	}
	if err := s.leadService.Update(r.Context(), org, id, principal(r).UserID, input); err != nil {
		s.writeLeadError(w, r, err)
		return
	}
	s.writeLead(w, r, org, id, http.StatusOK)
}

func (s *Server) writeLead(w http.ResponseWriter, r *http.Request, org, id string, status int) {
	item, err := s.leadService.Get(r.Context(), org, id)
	if err != nil {
		s.writeLeadError(w, r, err)
		return
	}
	writeJSON(w, status, item)
}

func (s *Server) writeLeadError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, leads.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, leads.ErrNotFound):
		writeError(w, http.StatusNotFound, "lead not found")
	case errors.Is(err, leads.ErrConversationAlreadyLinked):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, leads.ErrChangedElsewhere):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, leads.ErrOwnerUnavailable), errors.Is(err, leads.ErrConversationUnavailable), errors.Is(err, leads.ErrLossReasonRequired):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		s.serverError(w, r, err)
	}
}
