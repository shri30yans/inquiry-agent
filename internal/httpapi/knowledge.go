package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var knowledgeKinds = map[string]bool{"faq": true, "policy": true, "pricing": true, "product": true, "service": true, "hours": true, "other": true}

type saveKnowledgeInput struct {
	SupersedesID string     `json:"supersedes_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	SourceLabel  string     `json:"source_label"`
	SourceURL    string     `json:"source_url"`
	Tags         []string   `json:"tags"`
	ExpiresAt    *time.Time `json:"expires_at"`
	ReviewBy     *time.Time `json:"review_by"`
}

func (in *saveKnowledgeInput) normalize() error {
	in.SupersedesID = strings.TrimSpace(in.SupersedesID)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	in.SourceLabel = strings.TrimSpace(in.SourceLabel)
	in.SourceURL = strings.TrimSpace(in.SourceURL)
	if in.Kind == "" {
		in.Kind = "faq"
	}
	if !knowledgeKinds[in.Kind] {
		return errors.New("choose a supported knowledge type")
	}
	if utf8.RuneCountInString(in.Title) < 1 || utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.Body) < 1 || utf8.RuneCountInString(in.Body) > 12000 {
		return errors.New("title must be up to 200 characters and the answer up to 12000 characters")
	}
	if utf8.RuneCountInString(in.SourceLabel) > 160 || len(in.SourceURL) > 2000 {
		return errors.New("source label or URL is too long")
	}
	if in.SourceURL != "" {
		parsed, err := url.ParseRequestURI(in.SourceURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" {
			return errors.New("source URL must be a complete HTTP or HTTPS link")
		}
	}
	if in.SupersedesID != "" && ids.Validate(in.SupersedesID) != nil {
		return errors.New("invalid previous version id")
	}
	tags := make([]string, 0, len(in.Tags))
	seen := map[string]bool{}
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > 40 {
			return errors.New("each tag must be 40 characters or fewer")
		}
		key := strings.ToLower(tag)
		if !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	if len(tags) > 20 {
		return errors.New("use no more than 20 tags")
	}
	in.Tags = tags
	return nil
}

func (s *Server) knowledge(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.knowledgeRepo.List(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	role, member := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, knowledgeListResponse{Items: items, CanManage: member && role.IsAdmin()})
}

func (s *Server) createKnowledge(w http.ResponseWriter, r *http.Request, org string) {
	var in saveKnowledgeInput
	if !decodeRequest(w, r, &in, "invalid knowledge item") {
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	itemID, err := s.knowledgeRepo.Create(r.Context(), org, principal(r).UserID, toKnowledgeInput(in))
	if err != nil {
		s.writeKnowledgeError(w, r, err, "previous knowledge version not found")
		return
	}
	s.writeKnowledge(w, r, org, itemID, http.StatusCreated)
}

func toKnowledgeInput(in saveKnowledgeInput) knowledge.Input {
	return knowledge.Input{
		SupersedesID: in.SupersedesID,
		Kind:         in.Kind,
		Title:        in.Title,
		Body:         in.Body,
		SourceLabel:  in.SourceLabel,
		SourceURL:    in.SourceURL,
		Tags:         in.Tags,
		ExpiresAt:    in.ExpiresAt,
		ReviewBy:     in.ReviewBy,
	}
}

func (s *Server) searchKnowledge(w http.ResponseWriter, r *http.Request, org string) {
	chunks, err := s.knowledgeRepo.Search(r.Context(), org, r.URL.Query().Get("q"), 3)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": chunks})
}
func (s *Server) unansweredKnowledge(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.knowledgeRepo.ListUnanswered(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (s *Server) dismissUnanswered(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid question id")
		return
	}
	err := s.knowledgeRepo.DismissUnanswered(r.Context(), org, id)
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, "question not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (s *Server) resolveUnanswered(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid question id")
		return
	}
	var in struct {
		Answer string `json:"answer"`
	}
	if !decodeRequest(w, r, &in, "invalid answer") {
		return
	}
	item, err := s.knowledgeRepo.ResolveUnanswered(r.Context(), org, id, principal(r).UserID, in.Answer)
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, "question not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, item, http.StatusCreated)
}

func (s *Server) updateKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	var in saveKnowledgeInput
	if !decodeRequest(w, r, &in, "invalid knowledge update") {
		return
	}
	if in.SupersedesID != "" {
		writeError(w, http.StatusBadRequest, "a draft cannot change its version parent")
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.knowledgeRepo.Update(r.Context(), org, id, principal(r).UserID, toKnowledgeInput(in))
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, "knowledge item not found")
		return
	}
	if errors.Is(err, knowledge.ErrDraftOnly) {
		writeError(w, http.StatusConflict, "only draft knowledge can be edited; create a new version to change a published fact")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, id, http.StatusOK)
}

func (s *Server) publishKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	err := s.knowledgeRepo.Publish(r.Context(), org, id, principal(r).UserID)
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, "knowledge item not found")
		return
	}
	switch {
	case errors.Is(err, knowledge.ErrDraftOnly):
		writeError(w, http.StatusConflict, "only a draft can be published")
		return
	case errors.Is(err, knowledge.ErrExpired):
		writeError(w, http.StatusConflict, "expired knowledge cannot be published; update its expiration date first")
		return
	case errors.Is(err, knowledge.ErrDuplicateVersion):
		writeError(w, http.StatusConflict, "another knowledge version was published at the same time; reload and try again")
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	s.writeKnowledge(w, r, org, id, http.StatusOK)
}

func (s *Server) archiveKnowledge(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid knowledge item id")
		return
	}
	err := s.knowledgeRepo.Archive(r.Context(), org, id, principal(r).UserID)
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, "active knowledge item not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) writeKnowledge(w http.ResponseWriter, r *http.Request, org, id string, status int) {
	item, err := s.knowledgeRepo.Get(r.Context(), org, id)
	if err != nil {
		s.writeKnowledgeError(w, r, err, "knowledge item not found")
		return
	}
	writeJSON(w, status, item)
}

func (s *Server) writeKnowledgeError(w http.ResponseWriter, r *http.Request, err error, notFoundMessage string) {
	if errors.Is(err, knowledge.ErrNotFound) {
		writeError(w, http.StatusNotFound, notFoundMessage)
		return
	}
	if errors.Is(err, knowledge.ErrDuplicateVersion) {
		writeError(w, http.StatusConflict, "another draft already exists for this version")
		return
	}
	s.serverError(w, r, err)
}
