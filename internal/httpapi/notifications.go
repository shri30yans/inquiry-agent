package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/notifications"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) notifications(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.notificationRepo.List(r.Context(), org, principal(r).UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) markNotificationRead(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	if err := s.notificationRepo.MarkRead(r.Context(), org, principal(r).UserID, id); err != nil {
		if errors.Is(err, notifications.ErrNotificationNotFound) {
			writeError(w, http.StatusNotFound, "notification not found")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
