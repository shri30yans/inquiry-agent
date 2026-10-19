package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) conversations(w http.ResponseWriter, r *http.Request, org string) {
	filter := conversations.ListFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")), Channel: strings.TrimSpace(r.URL.Query().Get("channel")),
		Assignee: strings.TrimSpace(r.URL.Query().Get("assignee")), Priority: strings.TrimSpace(r.URL.Query().Get("priority")),
		Sort: strings.TrimSpace(r.URL.Query().Get("sort")), Tag: strings.TrimSpace(r.URL.Query().Get("tag")),
		Search: strings.TrimSpace(r.URL.Query().Get("q")), Cursor: strings.TrimSpace(r.URL.Query().Get("cursor")),
	}
	if !validConversationFilters(w, r, filter) {
		return
	}
	if raw := r.URL.Query().Get("unread"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "unread must be true or false")
			return
		}
		filter.UnreadOnly = value
	}
	page, err := s.conversationInbox.List(r.Context(), org, principal(r).UserID, filter)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if page.NextCursor != "" {
		w.Header().Set("X-Next-Cursor", page.NextCursor)
	}
	writeJSON(w, http.StatusOK, page.Items)
}

func validConversationFilters(w http.ResponseWriter, r *http.Request, filter conversations.ListFilter) bool {
	if filter.Status != "" && filter.Status != "all" && filter.Status != "archived" && !validListStatus(filter.Status) {
		writeError(w, http.StatusBadRequest, "unsupported conversation status")
		return false
	}
	if filter.Channel != "" && filter.Channel != "email" && filter.Channel != "whatsapp" && filter.Channel != "website" {
		writeError(w, http.StatusBadRequest, "unsupported conversation channel")
		return false
	}
	if filter.Priority != "" && !validListPriority(filter.Priority) {
		writeError(w, http.StatusBadRequest, "unsupported priority")
		return false
	}
	if filter.Sort != "" && filter.Sort != "recent" && filter.Sort != "priority" {
		writeError(w, http.StatusBadRequest, "unsupported conversation sort")
		return false
	}
	if filter.Assignee != "" && filter.Assignee != "unassigned" && ids.Validate(filter.Assignee) != nil {
		writeError(w, http.StatusBadRequest, "invalid assignee filter")
		return false
	}
	if filter.Cursor != "" && ids.Validate(filter.Cursor) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation cursor")
		return false
	}
	if utf8.RuneCountInString(filter.Tag) > 40 || utf8.RuneCountInString(filter.Search) > 160 {
		writeError(w, http.StatusBadRequest, "tag or search text is too long")
		return false
	}
	return true
}

func validListStatus(value string) bool {
	switch value {
	case "open", "waiting_customer", "pending_approval", "needs_attention", "resolved":
		return true
	}
	return false
}

func validListPriority(value string) bool {
	switch value {
	case "low", "normal", "high", "urgent":
		return true
	}
	return false
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	detail, err := s.conversationInbox.Detail(r.Context(), org, principal(r).UserID, id)
	if errors.Is(err, conversations.ErrInboxNotFound) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) updateConversation(w http.ResponseWriter, r *http.Request, org, id string) {
	var input conversations.UpdateInput
	if !decodeRequest(w, r, &input, "invalid conversation update") {
		return
	}
	if input.Status == nil && input.AssigneeUserID == nil && input.HumanTakeover == nil && input.Priority == nil {
		writeError(w, http.StatusBadRequest, "provide a status, priority, assignee, or AI handling update")
		return
	}
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	if input.Status != nil && !validUpdateStatus(*input.Status) {
		writeError(w, http.StatusBadRequest, "unsupported conversation status")
		return
	}
	if input.Priority != nil && !validListPriority(*input.Priority) {
		writeError(w, http.StatusBadRequest, "unsupported priority")
		return
	}
	if input.AssigneeUserID != nil && *input.AssigneeUserID != "" && ids.Validate(*input.AssigneeUserID) != nil {
		writeError(w, http.StatusBadRequest, "invalid assignee id")
		return
	}
	input.ActorID = principal(r).UserID
	result, err := s.conversationInbox.Update(r.Context(), org, id, input)
	if errors.Is(err, conversations.ErrInactiveAssignee) {
		writeError(w, http.StatusUnprocessableEntity, "assignee must be an active member of this workspace")
		return
	}
	if errors.Is(err, conversations.ErrInboxNotFound) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func validUpdateStatus(value string) bool {
	switch value {
	case "open", "waiting_customer", "needs_attention", "resolved", "archived":
		return true
	}
	return false
}
