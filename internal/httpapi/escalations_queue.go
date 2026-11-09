package httpapi

import (
	"net/http"
	"strings"
)

func (s *Server) escalationQueue(w http.ResponseWriter, r *http.Request, org string) {
	view := strings.TrimSpace(r.URL.Query().Get("view"))
	if view == "" {
		view = "active"
	}
	if view != "active" && view != "history" {
		writeError(w, http.StatusBadRequest, "view must be active or history")
		return
	}
	items, err := s.handlingEscalations.Queue(r.Context(), org, view)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
