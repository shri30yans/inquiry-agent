package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/presence"
)

func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request, org string) {
	if err := s.presence.Heartbeat(r.Context(), org, principal(r).UserID); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setPresenceStatus(w http.ResponseWriter, r *http.Request, org string) {
	var in struct {
		Status presence.Status `json:"status"`
	}
	if !decodeRequest(w, r, &in, "invalid presence status") {
		return
	}
	if err := s.presence.SetStatus(r.Context(), org, principal(r).UserID, in.Status); err != nil {
		if errors.Is(err, presence.ErrInvalidStatus) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) teamPresence(w http.ResponseWriter, r *http.Request, org string) {
	members, err := s.presence.List(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, members)
}
