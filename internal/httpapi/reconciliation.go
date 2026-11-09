package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) reconcileDelivery(w http.ResponseWriter, r *http.Request, org, messageID string) {
	if ids.Validate(messageID) != nil {
		writeError(w, http.StatusBadRequest, "invalid message id")
		return
	}
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeRequest(w, r, &input, "invalid reconciliation request") {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	input.Reason = strings.TrimSpace(input.Reason)
	if (input.Status != "delivered" && input.Status != "failed") || input.Reason == "" || len(input.Reason) > 1000 {
		writeError(w, http.StatusBadRequest, "choose delivered or failed and provide a reason of at most 1000 characters")
		return
	}
	principal := principal(r)
	err := s.replies.Reconcile(r.Context(), org, messageID, principal.UserID, input.Status, input.Reason)
	if errors.Is(err, delivery.ErrMessageNotFound) {
		writeError(w, http.StatusNotFound, "outbound message not found")
		return
	}
	if errors.Is(err, delivery.ErrReconciliationResolved) {
		writeError(w, http.StatusConflict, "message delivery is not awaiting reconciliation")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: input.Status})
}
