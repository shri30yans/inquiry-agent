package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type contactListResponse struct {
	Items     []contacts.Item `json:"items"`
	CanManage bool            `json:"can_manage"`
	HasMore   bool            `json:"has_more"`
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
	default:
		s.serverError(w, r, err)
	}
}
