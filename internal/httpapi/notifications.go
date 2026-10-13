package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type notificationView struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversation_id"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"created_at"`
	ReadAt         *time.Time `json:"read_at"`
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request, org string) {
	userID := principal(r).UserID
	rows, err := s.q.Query(r.Context(), `SELECT id::text,conversation_id::text,title,body,created_at,read_at FROM notifications WHERE org_id=$1::uuid AND user_id=$2::uuid ORDER BY read_at NULLS FIRST,created_at DESC LIMIT 50`, org, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]notificationView, 0)
	for rows.Next() {
		var item notificationView
		if err = rows.Scan(&item.ID, &item.ConversationID, &item.Title, &item.Body, &item.CreatedAt, &item.ReadAt); err != nil {
			s.serverError(w, r, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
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
	result, err := s.q.Exec(r.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE id=$1::uuid AND org_id=$2::uuid AND user_id=$3::uuid`, id, org, principal(r).UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "notification not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func notificationIDFromPath(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, "/notifications/"), "/read")
}
