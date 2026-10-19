package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type agentVersion struct {
	Version             int64                       `json:"version"`
	Name                string                      `json:"name"`
	Instructions        string                      `json:"instructions"`
	SafetyRules         string                      `json:"safety_rules"`
	Knowledge           json.RawMessage             `json:"knowledge_versions"`
	QualificationFields []agents.QualificationField `json:"qualification_fields"`
	Author              string                      `json:"author"`
	PublishedAt         string                      `json:"published_at"`
	Active              bool                        `json:"active"`
}

func (s *Server) agentVersions(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if !validAgentID(w, agentID) {
		return
	}
	versions, err := s.agentManager.Versions(r.Context(), org, agentID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := make([]agentVersion, 0, len(versions))
	for _, version := range versions {
		out = append(out, agentVersion{Version: version.Version, Name: version.Name, Instructions: version.Instructions,
			SafetyRules: version.SafetyRules, Knowledge: json.RawMessage(version.Knowledge), QualificationFields: version.QualificationFields, Author: version.Author,
			PublishedAt: version.PublishedAt.Format(time.RFC3339Nano), Active: version.Active})
	}
	writeJSON(w, http.StatusOK, struct {
		Versions []agentVersion `json:"versions"`
	}{out})
}

func (s *Server) publishAgent(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if !validAgentID(w, agentID) {
		return
	}
	var in struct {
		ExpectedRevision int64 `json:"expected_revision"`
	}
	if !decodeRequest(w, r, &in, "invalid publish request") {
		return
	}
	if in.ExpectedRevision < 1 {
		writeError(w, 400, "expected_revision is required")
		return
	}
	version, err := s.agentManager.Publish(r.Context(), org, agentID, principal(r).UserID, in.ExpectedRevision)
	if err != nil {
		switch {
		case errors.Is(err, agents.ErrAgentRevisionConflict):
			writeError(w, 409, "The Agent draft changed while publishing. Reload it before publishing.")
		case errors.Is(err, agents.ErrAgentNotPublishable):
			writeError(w, 400, "Agent name and guidance are required before publishing.")
		case db.IsNotFound(err):
			writeError(w, 404, "agent not found")
		default:
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Version int64  `json:"version"`
		Message string `json:"message"`
	}{version, "Agent version published"})
}

func (s *Server) rollbackAgent(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if !validAgentID(w, agentID) {
		return
	}
	var in struct {
		Version int64 `json:"version"`
	}
	if !decodeRequest(w, r, &in, "invalid rollback request") {
		return
	}
	if in.Version < 1 {
		writeError(w, 400, "version must be positive")
		return
	}
	err := s.agentManager.Rollback(r.Context(), org, agentID, principal(r).UserID, in.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "published version not found")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ActiveVersion int64 `json:"active_version"`
	}{in.Version})
}

func validAgentID(w http.ResponseWriter, id string) bool {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid agent id")
		return false
	}
	return true
}
