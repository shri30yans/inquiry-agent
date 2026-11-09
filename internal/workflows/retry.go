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
	repository := retryRepository{}
	err := r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		run, err := repository.lockRun(ctx, tx, orgID, workflowID, runID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRetryNotEligible
		}
		if err != nil {
			return err
		}
		event.VersionID, event.SourceMessageID, event.ConversationID = run.VersionID, run.SourceMessageID, run.ConversationID
		definitionJSON, inputJSON = run.Definition, run.Input
		runMode, runStatus, conversationStatus, retryIsStale = run.Mode, run.Status, run.ConversationStatus, run.Stale
		if (runMode != "live" && runMode != "retry") || (runStatus != "failed" && !(runStatus == "running" && retryIsStale)) || event.SourceMessageID == "" || event.ConversationID == "" || conversationStatus == "" || conversationStatus == "resolved" || conversationStatus == "archived" {
			return ErrRetryNotEligible
		}
		event.OrgID, event.WorkflowID = orgID, workflowID
		retry.ID, err = repository.createRun(ctx, tx, retryRunCreate{OrganizationID: orgID, WorkflowID: workflowID, VersionID: event.VersionID, SourceMessageID: event.SourceMessageID, ConversationID: event.ConversationID, Definition: definitionJSON, Input: inputJSON, RunID: runID, ActorID: actorID})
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
		message, err := repository.sourceMessage(ctx, r.database.Querier(), event.SourceMessageID, orgID, event.ConversationID)
		if err != nil {
			failure = "The original message is no longer available."
		} else {
			event.FromName, event.FromAddress = message.FromName, message.FromAddress
		}
	}
	event.Channel, event.Subject, event.Body = input.Channel, input.Subject, input.Body

	trace := make([]actionTrace, 0)
	if failure == "" {
		trace = make([]actionTrace, 0, len(evaluation.Actions))
		err = r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
			status, err := repository.lockRetryStatus(ctx, tx, retry.ID, orgID)
			if err != nil {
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
			return repository.complete(ctx, tx, retryCompletion{ID: retry.ID, Trace: traceJSON})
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
		if err = repository.fail(ctx, r.database.Querier(), retryFailure{ID: retry.ID, Trace: traceJSON, Detail: failure}); err != nil {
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
