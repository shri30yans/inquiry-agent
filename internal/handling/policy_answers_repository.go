package handling

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type PolicyAnswersScope struct {
	OrganizationID string
	PolicyID       string
}

type InsertKnownAnswerInput struct {
	OrganizationID string
	PolicyID       string
	Name           string
	Reply          string
}

type InsertKnownAnswerPhraseInput struct {
	OrganizationID string
	PolicyID       string
	AnswerID       string
	Phrase         string
}

type InsertPolicyEscalationInput struct {
	OrganizationID string
	PolicyID       string
	RuleID         string
}

type PolicyAnswersRepository struct{}

func (PolicyAnswersRepository) DeleteKnownAnswers(ctx context.Context, q db.Querier, scope PolicyAnswersScope) error {
	_, err := q.Exec(ctx, `DELETE FROM policy_known_answers WHERE org_id=$1::uuid AND policy_id=$2::uuid`, scope.OrganizationID, scope.PolicyID)
	return err
}

func (PolicyAnswersRepository) InsertKnownAnswer(ctx context.Context, q db.Querier, in InsertKnownAnswerInput) (string, error) {
	var id string
	err := q.QueryRow(ctx, `INSERT INTO policy_known_answers(org_id,policy_id,name,reply) VALUES($1::uuid,$2::uuid,$3,$4) RETURNING id::text`, in.OrganizationID, in.PolicyID, in.Name, in.Reply).Scan(&id)
	return id, err
}

func (PolicyAnswersRepository) InsertKnownAnswerPhrase(ctx context.Context, q db.Querier, in InsertKnownAnswerPhraseInput) error {
	_, err := q.Exec(ctx, `INSERT INTO policy_known_answer_phrases(org_id,policy_id,answer_id,phrase) VALUES($1::uuid,$2::uuid,$3::uuid,$4)`, in.OrganizationID, in.PolicyID, in.AnswerID, in.Phrase)
	return err
}

func (PolicyAnswersRepository) DeletePolicyEscalations(ctx context.Context, q db.Querier, scope PolicyAnswersScope) error {
	_, err := q.Exec(ctx, `DELETE FROM policy_escalation_rules WHERE org_id=$1::uuid AND policy_id=$2::uuid`, scope.OrganizationID, scope.PolicyID)
	return err
}

func (PolicyAnswersRepository) InsertPolicyEscalation(ctx context.Context, q db.Querier, in InsertPolicyEscalationInput) (pgconn.CommandTag, error) {
	return q.Exec(ctx, `INSERT INTO policy_escalation_rules(org_id,policy_id,rule_id)
    SELECT $1::uuid,$2::uuid,id FROM escalation_rules WHERE org_id=$1::uuid AND id=$3::uuid`, in.OrganizationID, in.PolicyID, in.RuleID)
}

const KnownAnswersJSON = `COALESCE((SELECT jsonb_agg(jsonb_build_object('name',k.name,'reply',k.reply,'phrases',
 (SELECT jsonb_agg(phrase ORDER BY normalized_phrase) FROM policy_known_answer_phrases f WHERE f.org_id=k.org_id AND f.policy_id=k.policy_id AND f.answer_id=k.id)) ORDER BY k.name,k.id)
 FROM policy_known_answers k WHERE k.org_id=p.org_id AND k.policy_id=p.id),'[]'::jsonb)`
