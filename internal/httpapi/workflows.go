package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

var errAutomationArchived = errors.New("archived automation cannot be edited")
var errAutomationNotFound = errors.New("automation draft not found")
var errAutomationChannelUnavailable = errors.New("connect and verify the selected channel before publishing this automation")
var errAutomationMemberUnavailable = errors.New("automation action refers to a user who is not an active workspace member")

type workflowSave struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Definition  workflows.Definition `json:"definition"`
}

type workflowSummary struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Status      string               `json:"status"`
	VersionID   string               `json:"version_id"`
	Version     int                  `json:"version"`
	Definition  workflows.Definition `json:"definition"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

type workflowListResponse struct {
	Items     []workflowSummary `json:"items"`
	CanManage bool              `json:"can_manage"`
}

type workflowRunResponse struct {
	ID              string          `json:"id"`
	VersionID       string          `json:"version_id"`
	Mode            string          `json:"mode"`
	Status          string          `json:"status"`
	SourceMessageID *string         `json:"source_message_id"`
	ConversationID  *string         `json:"conversation_id"`
	Definition      json.RawMessage `json:"definition"`
	Input           json.RawMessage `json:"input"`
	Trace           json.RawMessage `json:"trace"`
	Error           *string         `json:"error"`
	StartedAt       time.Time       `json:"started_at"`
	FinishedAt      time.Time       `json:"finished_at"`
	RetryOfRunID    *string         `json:"retry_of_run_id"`
	RetriedBy       string          `json:"retried_by"`
	CanRetry        bool            `json:"can_retry"`
}

type workflowRunsResponse struct {
	Items []workflowRunResponse `json:"items"`
}

func (s *Server) workflows(w http.ResponseWriter, r *http.Request, org string) {
	rows, err := s.q.Query(r.Context(), `SELECT w.id::text,w.name,w.description,w.status,COALESCE(v.id::text,''),COALESCE(v.version,0),COALESCE(v.definition,'{}'::jsonb),w.updated_at FROM workflows w LEFT JOIN LATERAL (SELECT id,version,definition FROM workflow_versions WHERE workflow_id=w.id ORDER BY version DESC LIMIT 1) v ON true WHERE w.org_id=$1::uuid AND w.status<>'archived' ORDER BY w.updated_at DESC`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	items := make([]workflowSummary, 0)
	for rows.Next() {
		var id, name, description, status, versionID string
		var version int
		var raw []byte
		var updated time.Time
		if err := rows.Scan(&id, &name, &description, &status, &versionID, &version, &raw, &updated); err != nil {
			s.serverError(w, r, err)
			return
		}
		var def workflows.Definition
		if err := json.Unmarshal(raw, &def); err != nil {
			s.serverError(w, r, err)
			return
		}
		items = append(items, workflowSummary{ID: id, Name: name, Description: description, Status: status, VersionID: versionID, Version: version, Definition: def, UpdatedAt: updated})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	role, _ := principal(r).RoleIn(org)
	writeJSON(w, 200, workflowListResponse{Items: items, CanManage: role.Allows(identity.ActionAutomationManage)})
}

func (s *Server) createWorkflow(w http.ResponseWriter, r *http.Request, org string) {
	var in workflowSave
	if !decodeRequest(w, r, &in, "invalid automation") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Name) < 1 || len(in.Name) > 140 || len(in.Description) > 2000 {
		writeError(w, 400, "automation name or description is invalid")
		return
	}
	_, definition, checksum, err := workflows.Checksum(in.Definition)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	var id string
	err = s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO workflows(org_id,name,description,created_by) VALUES($1::uuid,$2,$3,NULLIF($4,'')::uuid) RETURNING id::text`, org, in.Name, in.Description, principal(r).UserID).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO workflow_versions(org_id,workflow_id,version,definition,checksum,created_by) VALUES($1::uuid,$2::uuid,1,$3::jsonb,$4,NULLIF($5,'')::uuid)`, org, id, string(definition), checksum, principal(r).UserID)
		return err
	})
	if err != nil {
		if pgUnique(err) {
			writeError(w, 409, "an automation with that name already exists")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, 201, idResponse{ID: id})
}

func (s *Server) updateWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid automation id")
		return
	}
	var in workflowSave
	if !decodeRequest(w, r, &in, "invalid automation") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if len(in.Name) < 1 || len(in.Name) > 140 || len(in.Description) > 2000 {
		writeError(w, 400, "automation name or description is invalid")
		return
	}
	_, definition, checksum, err := workflows.Checksum(in.Definition)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	err = s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM workflows WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status); err != nil {
			return err
		}
		if status == "archived" {
			return errAutomationArchived
		}
		if _, err := tx.Exec(ctx, `UPDATE workflows SET name=$3,description=$4 WHERE id=$1::uuid AND org_id=$2::uuid`, id, org, in.Name, in.Description); err != nil {
			return err
		}
		var versionID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM workflow_versions WHERE workflow_id=$1::uuid AND status='draft' ORDER BY version DESC LIMIT 1 FOR UPDATE`, id).Scan(&versionID)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE workflow_versions SET definition=$2::jsonb,checksum=$3 WHERE id=$1::uuid`, versionID, string(definition), checksum)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var next int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version),0)+1 FROM workflow_versions WHERE workflow_id=$1::uuid`, id).Scan(&next); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO workflow_versions(org_id,workflow_id,version,definition,checksum,created_by) VALUES($1::uuid,$2::uuid,$3,$4::jsonb,$5,NULLIF($6,'')::uuid)`, org, id, next, string(definition), checksum, principal(r).UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "automation not found")
		return
	}
	if err != nil {
		if pgUnique(err) {
			writeError(w, 409, "an automation with that name already exists")
		} else if errors.Is(err, errAutomationArchived) {
			writeError(w, http.StatusConflict, err.Error())
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}

func (s *Server) publishWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid automation id")
		return
	}
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var versionID string
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT id::text,definition FROM workflow_versions WHERE workflow_id=$1::uuid AND org_id=$2::uuid AND status='draft' ORDER BY version DESC LIMIT 1 FOR UPDATE`, id, org).Scan(&versionID, &raw); err != nil {
			return err
		}
		var def workflows.Definition
		if err := json.Unmarshal(raw, &def); err != nil {
			return err
		}
		normalized, _, _, err := workflows.Checksum(def)
		if err != nil {
			return err
		}
		for _, channel := range normalized.Trigger.Channels {
			var connected bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channel_accounts WHERE org_id=$1::uuid AND channel=$2 AND status='active')`, org, channel).Scan(&connected); err != nil {
				return err
			}
			if !connected {
				return errAutomationChannelUnavailable
			}
		}
		allActions := append(append([]workflows.Action(nil), normalized.Actions...), normalized.ElseActions...)
		for _, a := range allActions {
			if a.UserID != "" {
				var active bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, a.UserID).Scan(&active); err != nil {
					return err
				}
				if !active {
					return errAutomationMemberUnavailable
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE workflow_versions SET status='retired' WHERE workflow_id=$1::uuid AND status='published'`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE workflow_versions SET status='published',published_by=NULLIF($2,'')::uuid,published_at=now() WHERE id=$1::uuid`, versionID, principal(r).UserID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE workflows SET status='active',current_version_id=$2::uuid,active_since=now() WHERE id=$1::uuid AND org_id=$3::uuid`, id, versionID, org)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, errAutomationNotFound.Error())
		return
	}
	if err != nil {
		if errors.Is(err, errAutomationChannelUnavailable) || errors.Is(err, errAutomationMemberUnavailable) {
			writeError(w, 400, err.Error())
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}

func (s *Server) setWorkflowStatus(w http.ResponseWriter, r *http.Request, org, id, status string) {
	if ids.Validate(id) != nil {
		writeError(w, 400, "invalid automation id")
		return
	}
	result, err := s.q.Exec(r.Context(), `UPDATE workflows SET status=$3,active_since=CASE WHEN $3='active' THEN now() ELSE active_since END WHERE id=$1::uuid AND org_id=$2::uuid AND ((status='active' AND $3='paused') OR (status='paused' AND $3='active'))`, id, org, status)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, 409, "automation cannot change to that status")
		return
	}
	writeJSON(w, 200, operationResponse{OK: true})
}

func (s *Server) simulateWorkflow(w http.ResponseWriter, r *http.Request, org, id string) {
	var in struct {
		Definition workflows.Definition `json:"definition"`
		Input      workflows.Input      `json:"input"`
	}
	if !decodeRequest(w, r, &in, "invalid simulation input") {
		return
	}
	var def workflows.Definition
	if id != "new" {
		if ids.Validate(id) != nil {
			writeError(w, 400, "invalid automation id")
			return
		}
		var raw []byte
		if err := s.q.QueryRow(r.Context(), `SELECT definition FROM workflow_versions WHERE workflow_id=$1::uuid AND org_id=$2::uuid AND status='draft' ORDER BY version DESC LIMIT 1`, id, org).Scan(&raw); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.serverError(w, r, err)
			return
		} else if err == nil {
			if err := json.Unmarshal(raw, &def); err != nil {
				s.serverError(w, r, err)
				return
			}
		}
	}
	if in.Definition.Schema != "" {
		def = in.Definition
	}
	normalized, err := workflows.NormalizeAndValidate(def)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, workflows.Evaluate(normalized, in.Input))
}

func (s *Server) workflowRuns(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid automation id")
		return
	}
	rows, err := s.q.Query(r.Context(), `SELECT r.id::text,r.workflow_version_id::text,r.mode,r.status,r.source_message_id::text,r.conversation_id::text,r.definition_snapshot,r.input_snapshot,r.trace,r.error_detail,r.started_at,r.finished_at,r.retry_of_run_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),
		(r.mode IN ('live','retry') AND (r.status='failed' OR (r.status='running' AND r.started_at<=now()-interval '5 minutes')) AND c.status NOT IN ('resolved','archived') AND r.source_message_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM workflow_runs retry WHERE retry.retry_of_run_id=r.id))
		FROM workflow_runs r LEFT JOIN users u ON u.id=r.retried_by_user_id LEFT JOIN conversations c ON c.id=r.conversation_id AND c.org_id=r.org_id WHERE r.org_id=$1::uuid AND r.workflow_id=$2::uuid ORDER BY r.started_at DESC LIMIT 100`, org, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	runs := make([]workflowRunResponse, 0)
	for rows.Next() {
		var rid, vid, mode, status string
		var messageID, conversationID, detail, retryOf *string
		var retriedBy string
		var canRetry bool
		var definition, input, trace []byte
		var started, finished time.Time
		if err := rows.Scan(&rid, &vid, &mode, &status, &messageID, &conversationID, &definition, &input, &trace, &detail, &started, &finished, &retryOf, &retriedBy, &canRetry); err != nil {
			s.serverError(w, r, err)
			return
		}
		runs = append(runs, workflowRunResponse{ID: rid, VersionID: vid, Mode: mode, Status: status, SourceMessageID: messageID, ConversationID: conversationID, Definition: json.RawMessage(definition), Input: json.RawMessage(input), Trace: json.RawMessage(trace), Error: detail, StartedAt: started, FinishedAt: finished, RetryOfRunID: retryOf, RetriedBy: retriedBy, CanRetry: canRetry})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, workflowRunsResponse{Items: runs})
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

func pgUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
