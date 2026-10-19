package httpapi

import (
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) rejectAssistantDraft(w http.ResponseWriter, r *http.Request, org, draftID string) {
	if ids.Validate(draftID) != nil {
		writeError(w, http.StatusBadRequest, "invalid draft id")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeRequest(w, r, &in, "invalid draft rejection") {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 1000 {
		writeError(w, http.StatusBadRequest, "provide a rejection reason of 1 to 1000 characters")
		return
	}
	changed, err := s.replies.RejectDraft(r.Context(), org, draftID, principal(r).UserID, in.Reason)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !changed {
		writeError(w, http.StatusConflict, "draft is no longer awaiting review")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
