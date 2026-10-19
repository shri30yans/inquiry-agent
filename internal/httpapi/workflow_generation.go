package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
)

func (s *Server) generateWorkflow(w http.ResponseWriter, r *http.Request, org string) {
	if !s.limitAction(w, r, "workflow.generate", 5, time.Minute) {
		return
	}
	if s.workflowBuilder == nil {
		writeError(w, http.StatusServiceUnavailable, "configure OPENAI_API_KEY to generate workflow drafts")
		return
	}
	var input struct {
		Goal     string   `json:"goal"`
		Channels []string `json:"channels"`
	}
	if !decodeRequest(w, r, &input, "invalid workflow request") {
		return
	}
	input.Goal = strings.TrimSpace(input.Goal)
	if input.Goal == "" || len([]rune(input.Goal)) > 2000 || len(input.Channels) == 0 || len(input.Channels) > 2 {
		writeError(w, http.StatusBadRequest, "describe the goal in 1 to 2000 characters and choose one or more channels")
		return
	}
	generated, err := s.workflowBuilder.Generate(r.Context(), org, input.Goal, input.Channels)
	if err != nil {
		if errors.Is(err, workflowbuilder.ErrDisconnectedChannel) {
			writeError(w, http.StatusBadRequest, "select only channels that are connected and verified")
			return
		}
		if errors.Is(err, workflowbuilder.ErrTooManyMembers) {
			writeError(w, http.StatusConflict, "this workspace has too many active members for automatic workflow assignment; configure actions manually")
			return
		}
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "describe the workflow") || strings.Contains(err.Error(), "select one or more connected channels") || strings.Contains(err.Error(), "unsupported workflow channel") {
			status = http.StatusBadRequest
		}
		writeError(w, status, secrets.Redact(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, generated)
}
