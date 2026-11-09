package httpapi

import (
	"errors"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"net/http"
	"strconv"
)

func (s *Server) conversationNotes(w http.ResponseWriter, r *http.Request, org string) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := r.PathValue("id")
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid conversation id")
		return
	}
	limit := 30
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeError(w, 400, "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	page, err := s.notes.List(r.Context(), org, id, r.URL.Query().Get("before"), limit)
	if err != nil {
		s.writeNoteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) addConversationNote(w http.ResponseWriter, r *http.Request, org string) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := r.PathValue("id")
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid conversation id")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	var input struct {
		RequestID        string   `json:"client_request_id"`
		Body             string   `json:"body"`
		MentionedUserIDs []string `json:"mentioned_user_ids"`
	}
	if !decodeRequest(w, r, &input, "invalid note") {
		return
	}
	if len(input.MentionedUserIDs) > 20 {
		writeError(w, 400, "at most 20 teammates may be mentioned")
		return
	}
	note, created, err := s.notes.AddWithMentions(r.Context(), org, id, principal(r).UserID, input.RequestID, input.Body, input.MentionedUserIDs)
	if err != nil {
		s.writeNoteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, note)
}

func (s *Server) writeNoteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, conversations.ErrNoteInvalid):
		writeError(w, 400, err.Error())
	case errors.Is(err, conversations.ErrNoteConflict):
		writeError(w, 409, conversations.ErrNoteConflict.Error())
	case errors.Is(err, conversations.ErrNoteNotFound):
		writeError(w, 404, conversations.ErrNoteNotFound.Error())
	case errors.Is(err, conversations.ErrNoteForbidden):
		writeError(w, 403, conversations.ErrNoteForbidden.Error())
	default:
		s.serverError(w, r, err)
	}
}
