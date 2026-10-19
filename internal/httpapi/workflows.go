package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

var errAutomationNotFound = errors.New("automation draft not found")

type workflowSave struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Definition  workflows.Definition `json:"definition"`
}

type workflowListResponse struct {
	Items     []workflows.Summary `json:"items"`
	CanManage bool                `json:"can_manage"`
	HasMore   bool                `json:"has_more"`
}

type workflowRunsResponse struct {
	Items []workflows.RunSummary `json:"items"`
}

func (s *Server) workflows(w http.ResponseWriter, r *http.Request, org string) {
	limit, offset, ok := pageRequest(w, r, 100, 200)
	if !ok {
		return
	}
	items, hasMore, err := s.workflowRepo.List(r.Context(), org, limit, offset)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	role, _ := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, workflowListResponse{Items: items, CanManage: role.Allows(identity.ActionAutomationManage), HasMore: hasMore})
}

func (s *Server) createWorkflow(w http.ResponseWriter, r *http.Request, org string) {
	var in workflowSave
	if !decodeRequest(w, r, &in, "invalid automation") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Name) < 1 || len(in.Name) > 140 || len(in.Description) > 2000 {
		writeError(w, http.StatusBadRequest, "automation name or description is invalid")
		return
	}
	_, definition, checksum, err := workflows.Checksum(in.Definition)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.workflowRepo.Create(r.Context(), org, principal(r).UserID, in.Name, in.Description, definition, checksum)
	if err != nil {
		if errors.Is(err, workflows.ErrNameConflict) {
			writeError(w, http.StatusConflict, "an automation with that name already exists")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) updateWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid automation id")
		return
	}
	var in workflowSave
	if !decodeRequest(w, r, &in, "invalid automation") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Name) < 1 || len(in.Name) > 140 || len(in.Description) > 2000 {
		writeError(w, http.StatusBadRequest, "automation name or description is invalid")
		return
	}
	_, definition, checksum, err := workflows.Checksum(in.Definition)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err = s.workflowRepo.Update(r.Context(), org, id, principal(r).UserID, in.Name, in.Description, definition, checksum)
	switch {
	case errors.Is(err, workflows.ErrNotFound):
		writeError(w, http.StatusNotFound, "automation not found")
		return
	case errors.Is(err, workflows.ErrNameConflict):
		writeError(w, http.StatusConflict, "an automation with that name already exists")
		return
	case errors.Is(err, workflows.ErrArchived):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) publishWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid automation id")
		return
	}
	err := s.workflowRepo.Publish(r.Context(), org, id, principal(r).UserID)
	switch {
	case errors.Is(err, workflows.ErrNotFound):
		writeError(w, http.StatusNotFound, errAutomationNotFound.Error())
		return
	case errors.Is(err, workflows.ErrChannelUnavailable):
		writeError(w, http.StatusBadRequest, "connect and verify the selected channel before publishing this automation")
		return
	case errors.Is(err, workflows.ErrMemberUnavailable):
		writeError(w, http.StatusBadRequest, "automation action refers to a user who is not an active workspace member")
		return
	case errors.Is(err, workflows.ErrArchived):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) setWorkflowStatus(w http.ResponseWriter, r *http.Request, org, id, status string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid automation id")
		return
	}
	if err := s.workflowRepo.SetStatus(r.Context(), org, id, status); err != nil {
		if errors.Is(err, workflows.ErrStatusConflict) {
			writeError(w, http.StatusConflict, "automation cannot change to that status")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, operationResponse{OK: true})
}

func (s *Server) simulateWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	var in struct {
		Definition workflows.Definition `json:"definition"`
		Input      workflows.Input      `json:"input"`
	}
	if !decodeRequest(w, r, &in, "invalid simulation input") {
		return
	}
	var definition workflows.Definition
	if id != "new" {
		if ids.Validate(id) != nil {
			writeError(w, http.StatusBadRequest, "invalid automation id")
			return
		}
		saved, found, err := s.workflowRepo.Draft(r.Context(), org, id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if found {
			definition = saved
		}
	}
	if in.Definition.Schema != "" {
		definition = in.Definition
	}
	normalized, err := workflows.NormalizeAndValidate(definition)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, workflows.Evaluate(normalized, in.Input))
}

func (s *Server) workflowRuns(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid automation id")
		return
	}
	runs, err := s.workflowRepo.Runs(r.Context(), org, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workflowRunsResponse{Items: runs})
}

func (s *Server) retryWorkflowRun(w http.ResponseWriter, r *http.Request, org, workflowID, runID string) {
	if ids.Validate(workflowID) != nil || ids.Validate(runID) != nil {
		writeError(w, http.StatusBadRequest, "invalid workflow run")
		return
	}
	result, err := s.workflowRuntime.RetryRun(r.Context(), org, workflowID, runID, principal(r).UserID)
	if errors.Is(err, workflows.ErrRetryNotEligible) {
		writeError(w, http.StatusConflict, "only eligible failed or stalled attempts for an active conversation can be retried")
		return
	}
	if errors.Is(err, workflows.ErrRetryAlreadyStarted) {
		writeError(w, http.StatusConflict, "this run already has a retry attempt; retry the latest failed attempt instead")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) workflow(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid message rule id")
		return
	}
	item, err := s.workflowRepo.Get(r.Context(), org, id)
	if errors.Is(err, workflows.ErrNotFound) {
		writeError(w, http.StatusNotFound, "message rule not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	role, _ := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, struct {
		Item      workflows.Summary `json:"item"`
		CanManage bool              `json:"can_manage"`
	}{item, role.Allows(identity.ActionAutomationManage)})
}
