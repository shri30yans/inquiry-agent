package httpapi

import (
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/health"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

type workspaceHealth = health.Workspace

func (s *Server) workspaceHealth(w http.ResponseWriter, r *http.Request, org string) {
	if !s.requireAction(w, r, org, identity.ActionInboxRead) {
		return
	}
	result, err := s.health.Workspace(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
