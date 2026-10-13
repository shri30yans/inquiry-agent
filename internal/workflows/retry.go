package workflows

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	ErrRetryNotEligible    = errors.New("workflow run is not eligible for retry")
	ErrRetryAlreadyStarted = errors.New("this workflow run already has a retry attempt")
)

// RetryResult is the outcome of one operator-initiated workflow attempt.
type RetryResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// RetryRun starts one audited retry attempt from the failed run's immutable
// workflow and input snapshots. Workflow actions and the success status commit
// together, so a retry cannot commit only part of its database actions.
func (r *Runtime) RetryRun(ctx context.Context, orgID, workflowID, runID, actorID string) (RetryResult, error) {
	var event liveEvent
	var definitionJSON, inputJSON []byte
	var conversationStatus, runMode, runStatus string
	var retryIsStale bool
	var retry RetryResult
	err := r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		err := tx.QueryRow(ctx, `SELECT r.workflow_version_id::text,COALESCE(r.source_message_id::text,''),COALESCE(r.conversation_id::text,''),
			r.definition_snapshot,r.input_snapshot,r.mode,r.status,
			COALESCE(c.status,''),(r.status='running' AND r.started_at<=now()-interval '5 minutes')
			FROM workflow_runs r LEFT JOIN conversations c ON c.id=r.conversation_id AND c.org_id=r.org_id
			WHERE r.id=$1::uuid AND r.workflow_id=$2::uuid AND r.org_id=$3::uuid FOR UPDATE OF r`, runID, workflowID, orgID).
			Scan(&event.VersionID, &event.SourceMessageID, &event.ConversationID, &definitionJSON, &inputJSON, &runMode, &runStatus, &conversationStatus, &retryIsStale)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRetryNotEligible
		}
		if err != nil {
			return err
		}
		if (runMode != "live" && runMode != "retry") || (runStatus != "failed" && !(runStatus == "running" && retryIsStale)) || event.SourceMessageID == "" || event.ConversationID == "" || conversationStatus == "" || conversationStatus == "resolved" || conversationStatus == "archived" {
			return ErrRetryNotEligible
		}
		event.OrgID, event.WorkflowID = orgID, workflowID
		err = tx.QueryRow(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace,retry_of_run_id,retried_by_user_id)
			VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'retry','running',$6::jsonb,$7::jsonb,'{}'::jsonb,$8::uuid,NULLIF($9,'')::uuid)
			RETURNING id::text`, orgID, workflowID, event.VersionID, event.SourceMessageID, event.ConversationID, string(definitionJSON), string(inputJSON), runID, actorID).Scan(&retry.ID)
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return RetryResult{}, ErrRetryAlreadyStarted
		}
		return RetryResult{}, err
	}

	var input Input
	var definition Definition
	failure := ""
	if err := json.Unmarshal(inputJSON, &input); err != nil {
		failure = "The saved workflow input could not be read."
	}
	if failure == "" {
		if err := json.Unmarshal(definitionJSON, &definition); err != nil {
			failure = "The saved workflow definition could not be read."
		}
	}
	var evaluation Evaluation
	if failure == "" {
		definition, err = NormalizeAndValidate(definition)
		if err != nil {
			failure = "The saved workflow definition is no longer valid."
		} else {
			evaluation = Evaluate(definition, input)
			if !evaluation.ShouldRun {
				failure = "The original input no longer matches the saved workflow."
			}
		}
	}
	if failure == "" {
		err = r.database.Querier().QueryRow(ctx, `SELECT COALESCE(from_name,''),COALESCE(from_addr::text,'') FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, event.SourceMessageID, orgID, event.ConversationID).Scan(&event.FromName, &event.FromAddress)
		if err != nil {
			failure = "The original message is no longer available."
		}
	}
	event.Channel, event.Subject, event.Body = input.Channel, input.Subject, input.Body

	trace := make([]actionTrace, 0)
	if failure == "" {
		trace = make([]actionTrace, 0, len(evaluation.Actions))
		err = r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM workflow_runs WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, retry.ID, orgID).Scan(&status); err != nil {
				return err
			}
			if status != "running" {
				return ErrRetryNotEligible
			}
			for _, action := range evaluation.Actions {
				output, actionErr := r.executeAction(ctx, tx, event, retry.ID, action)
				if actionErr != nil {
					trace = append(trace, actionTrace{Key: action.Key, Type: action.Type, Status: "failed", Error: actionError(actionErr)})
					return actionErr
				}
				trace = append(trace, actionTrace{Key: action.Key, Type: action.Type, Status: "succeeded", Output: output})
			}
			traceJSON, err := retryTrace(evaluation, trace, false)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE workflow_runs SET status='completed',trace=$2::jsonb,error_detail=NULL,finished_at=now() WHERE id=$1::uuid AND status='running'`, retry.ID, string(traceJSON))
			return err
		})
		if err != nil {
			failure = actionError(err)
		}
	}

	if failure != "" {
		for i := range trace {
			if trace[i].Status == "succeeded" {
				trace[i].Status = "rolled_back"
				trace[i].Output = nil
			}
		}
		traceJSON, traceErr := retryTrace(evaluation, trace, true)
		if traceErr != nil {
			return RetryResult{}, traceErr
		}
		_, err = r.database.Querier().Exec(ctx, `UPDATE workflow_runs SET status='failed',trace=$2::jsonb,error_detail=$3,finished_at=now() WHERE id=$1::uuid AND status='running'`, retry.ID, string(traceJSON), failure)
		if err != nil {
			return RetryResult{}, err
		}
		retry.Status, retry.Error = "failed", failure
		return retry, nil
	}
	retry.Status = "completed"
	return retry, nil
}

func retryTrace(evaluation Evaluation, actions []actionTrace, rolledBack bool) ([]byte, error) {
	return json.Marshal(workflowTrace{
		Branch:                evaluation.Branch,
		Conditions:            evaluation.Conditions,
		Actions:               actions,
		TransactionRolledBack: rolledBack,
	})
}
