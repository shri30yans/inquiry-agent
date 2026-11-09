package workflows

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type retryRepository struct{}

type retryRunRecord struct {
	VersionID, SourceMessageID, ConversationID string
	Definition, Input                          []byte
	Mode, Status, ConversationStatus           string
	Stale                                      bool
}
type retryRunCreate struct {
	OrganizationID, WorkflowID, VersionID, SourceMessageID, ConversationID string
	Definition, Input                                                      []byte
	RunID, ActorID                                                         string
}
type retrySourceMessage struct{ FromName, FromAddress string }
type retryCompletion struct {
	ID    string
	Trace []byte
}
type retryFailure struct {
	ID     string
	Trace  []byte
	Detail string
}

func (retryRepository) lockRun(ctx context.Context, tx db.Querier, org, workflow, id string) (retryRunRecord, error) {
	var run retryRunRecord
	err := tx.QueryRow(ctx, `SELECT r.workflow_version_id::text,COALESCE(r.source_message_id::text,''),COALESCE(r.conversation_id::text,''),r.definition_snapshot,r.input_snapshot,r.mode,r.status,COALESCE(c.status,''),(r.status='running' AND r.started_at<=now()-interval '5 minutes') FROM workflow_runs r LEFT JOIN conversations c ON c.id=r.conversation_id AND c.org_id=r.org_id WHERE r.id=$1::uuid AND r.workflow_id=$2::uuid AND r.org_id=$3::uuid FOR UPDATE OF r`, id, workflow, org).Scan(&run.VersionID, &run.SourceMessageID, &run.ConversationID, &run.Definition, &run.Input, &run.Mode, &run.Status, &run.ConversationStatus, &run.Stale)
	return run, err
}

func (retryRepository) createRun(ctx context.Context, tx db.Querier, in retryRunCreate) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace,retry_of_run_id,retried_by_user_id) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'retry','running',$6::jsonb,$7::jsonb,'{}'::jsonb,$8::uuid,NULLIF($9,'')::uuid) RETURNING id::text`, in.OrganizationID, in.WorkflowID, in.VersionID, in.SourceMessageID, in.ConversationID, string(in.Definition), string(in.Input), in.RunID, in.ActorID).Scan(&id)
	return id, err
}

func (retryRepository) sourceMessage(ctx context.Context, q db.Querier, messageID, org, conversation string) (retrySourceMessage, error) {
	var message retrySourceMessage
	err := q.QueryRow(ctx, `SELECT COALESCE(from_name,''),COALESCE(from_addr::text,'') FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, messageID, org, conversation).Scan(&message.FromName, &message.FromAddress)
	return message, err
}

func (retryRepository) lockRetryStatus(ctx context.Context, tx db.Querier, id, org string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM workflow_runs WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&status)
	return status, err
}

func (retryRepository) complete(ctx context.Context, tx db.Querier, in retryCompletion) error {
	_, err := tx.Exec(ctx, `UPDATE workflow_runs SET status='completed',trace=$2::jsonb,error_detail=NULL,finished_at=now() WHERE id=$1::uuid AND status='running'`, in.ID, string(in.Trace))
	return err
}

func (retryRepository) fail(ctx context.Context, q db.Querier, in retryFailure) error {
	_, err := q.Exec(ctx, `UPDATE workflow_runs SET status='failed',trace=$2::jsonb,error_detail=$3,finished_at=now() WHERE id=$1::uuid AND status='running'`, in.ID, string(in.Trace), in.Detail)
	return err
}
