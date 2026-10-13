package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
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
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var current string
		err := tx.QueryRow(ctx, `SELECT m.delivery_status FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id WHERE m.id=$1::uuid AND m.org_id=$2::uuid AND m.direction='outbound' FOR UPDATE OF m`, messageID, org).Scan(&current)
		if err != nil {
			return err
		}
		if current != "unknown" {
			return errDeliveryAlreadyResolved
		}
		if _, err = tx.Exec(ctx, `UPDATE messages SET delivery_status=$2,reconcile_required=false,delivery_checked_at=now() WHERE id=$1::uuid AND org_id=$3::uuid AND reconcile_required`, messageID, input.Status, org); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO delivery_reconciliation_events(org_id,message_id,actor_user_id,previous_status,resolved_status,reason) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,'unknown',$4,$5)`, org, messageID, principal.UserID, input.Status, input.Reason)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "outbound message not found")
		return
	}
	if errors.Is(err, errDeliveryAlreadyResolved) {
		writeError(w, http.StatusConflict, "message delivery is not awaiting reconciliation")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: input.Status})
}

var errDeliveryAlreadyResolved = errors.New("delivery is not awaiting reconciliation")
