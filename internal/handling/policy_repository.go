package handling

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	ErrPolicyNotFound   = errors.New("handling: policy not found")
	ErrChannelNotFound  = errors.New("handling: channel not found")
	ErrAgentNotFound    = errors.New("handling: selected Agent does not belong to this workspace")
	ErrAgentUnpublished = errors.New("handling: selected Agent has no published version")
	ErrRevisionConflict = errors.New("handling: policy revision conflict")
)

type PolicyRepository struct {
	q  db.Querier
	tx Transactions
}

func NewPolicyRepository(q db.Querier, tx Transactions) (*PolicyRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("handling: policy repository needs database and transactions")
	}
	return &PolicyRepository{q: q, tx: tx}, nil
}

type PolicyCatalog struct {
	Policies   []Policy `json:"policies"`
	Configured bool     `json:"configured"`
	CanManage  bool     `json:"can_manage"`
}

func (r *PolicyRepository) List(ctx context.Context, org string) ([]Policy, error) {
	rows, err := r.q.Query(ctx, `SELECT p.id::text,p.name,p.response_mode,p.handoff_message,p.agent_id::text,a.name,
		p.is_system_default,p.revision,`+KnownAnswersJSON+`,ARRAY(SELECT rule_id::text FROM policy_escalation_rules e WHERE e.org_id=p.org_id AND e.policy_id=p.id ORDER BY rule_id)
		FROM handling_policies p LEFT JOIN agents a ON a.id=p.agent_id AND a.org_id=p.org_id
		WHERE p.org_id=$1::uuid ORDER BY p.created_at,p.id`, org)
	if err != nil {
		return nil, fmt.Errorf("handling: list policies: %w", err)
	}
	defer rows.Close()
	items := make([]Policy, 0)
	for rows.Next() {
		var p Policy
		var answers []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.ResponseMode, &p.HandoffMessage, &p.AgentID, &p.AgentName, &p.IsSystemDefault, &p.Revision, &answers, &p.EscalationRuleIDs); err != nil {
			return nil, fmt.Errorf("handling: scan policy: %w", err)
		}
		if err := json.Unmarshal(answers, &p.KnownAnswers); err != nil {
			return nil, fmt.Errorf("handling: decode known answers: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("handling: read policies: %w", err)
	}
	return items, nil
}

func (r *PolicyRepository) HandoffForAgent(ctx context.Context, org, agentID string) (string, error) {
	var message string
	err := r.q.QueryRow(ctx, `SELECT COALESCE((SELECT p.handoff_message FROM handling_policies p WHERE p.org_id=$1::uuid AND p.agent_id=$2::uuid ORDER BY p.updated_at DESC LIMIT 1),$3)`, org, agentID, DefaultHandoffMessage).Scan(&message)
	if err != nil {
		return "", fmt.Errorf("handling: load Agent handoff message: %w", err)
	}
	return message, nil
}

func (r *PolicyRepository) Create(ctx context.Context, org, actor string, in PolicyInput) (Policy, error) {
	var p Policy
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		err := tx.QueryRow(ctx, `INSERT INTO handling_policies(org_id,name,response_mode,handoff_message,agent_id,updated_by)
		SELECT $1::uuid,$2,$3,$4,$5::uuid,$6::uuid
		WHERE $5::uuid IS NULL OR EXISTS (SELECT 1 FROM agents a WHERE a.org_id=$1::uuid AND a.id=$5::uuid AND EXISTS(SELECT 1 FROM agent_activations x WHERE x.org_id=a.org_id AND x.agent_id=a.id))
		RETURNING id::text,name,response_mode,handoff_message,agent_id::text,
		(SELECT a.name FROM agents a WHERE a.org_id=handling_policies.org_id AND a.id=handling_policies.agent_id),revision`, org, in.Name, in.ResponseMode, in.HandoffMessage, in.AgentID, actor).
			Scan(&p.ID, &p.Name, &p.ResponseMode, &p.HandoffMessage, &p.AgentID, &p.AgentName, &p.Revision)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) && in.AgentID != nil {
				var exists bool
				if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agents WHERE org_id=$1::uuid AND id=$2::uuid)`, org, *in.AgentID).Scan(&exists); e != nil {
					return e
				}
				if exists {
					return ErrAgentUnpublished
				}
				return ErrAgentNotFound
			}
			return err
		}
		answers := toKnownAnswers(in.KnownAnswers)
		if err := ReplaceKnownAnswers(ctx, tx, org, p.ID, answers); err != nil {
			return err
		}
		return ReplacePolicyEscalations(ctx, tx, org, p.ID, in.EscalationRuleIDs)
	})
	if err == nil {
		p.KnownAnswers = append([]PolicyAnswer(nil), in.KnownAnswers...)
		p.EscalationRuleIDs = append([]string(nil), in.EscalationRuleIDs...)
	}
	return p, err
}

func (r *PolicyRepository) Update(ctx context.Context, org, id, actor string, in PolicyInput) (Policy, error) {
	var p Policy
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if in.AgentID != nil {
			var found bool
			err := tx.QueryRow(ctx, `SELECT true FROM agents a WHERE a.org_id=$1::uuid AND a.id=$2::uuid AND EXISTS(SELECT 1 FROM agent_activations x WHERE x.org_id=a.org_id AND x.agent_id=a.id)`, org, *in.AgentID).Scan(&found)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					var exists bool
					if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agents WHERE org_id=$1::uuid AND id=$2::uuid)`, org, *in.AgentID).Scan(&exists); e != nil {
						return e
					}
					if exists {
						return ErrAgentUnpublished
					}
					return ErrAgentNotFound
				}
				return err
			}
		}
		err := tx.QueryRow(ctx, `UPDATE handling_policies p SET name=$3,response_mode=$4,handoff_message=$5,agent_id=$6::uuid,updated_by=$7::uuid
		WHERE p.org_id=$1::uuid AND p.id=$2::uuid AND p.revision=$8
		RETURNING p.id::text,p.name,p.response_mode,p.handoff_message,p.agent_id::text,(SELECT a.name FROM agents a WHERE a.org_id=p.org_id AND a.id=p.agent_id),p.is_system_default,p.revision`, org, id, in.Name, in.ResponseMode, in.HandoffMessage, in.AgentID, actor, in.ExpectedRevision).
			Scan(&p.ID, &p.Name, &p.ResponseMode, &p.HandoffMessage, &p.AgentID, &p.AgentName, &p.IsSystemDefault, &p.Revision)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				var exists bool
				if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM handling_policies WHERE org_id=$1::uuid AND id=$2::uuid)`, org, id).Scan(&exists); e != nil {
					return e
				}
				if exists {
					return ErrRevisionConflict
				}
				return ErrPolicyNotFound
			}
			return err
		}
		if err := ReplaceKnownAnswers(ctx, tx, org, p.ID, toKnownAnswers(in.KnownAnswers)); err != nil {
			return err
		}
		return ReplacePolicyEscalations(ctx, tx, org, p.ID, in.EscalationRuleIDs)
	})
	return p, err
}

func (r *PolicyRepository) AssignDefault(ctx context.Context, org, channelID, policyID, actor string) error {
	return r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var found bool
		if err := tx.QueryRow(ctx, `SELECT true FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, channelID, org).Scan(&found); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrChannelNotFound
			}
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT true FROM handling_policies WHERE id=$1::uuid AND org_id=$2::uuid`, policyID, org).Scan(&found); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrPolicyNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE channel_policy_assignments SET is_default=false WHERE org_id=$1::uuid AND channel_account_id=$2::uuid AND is_default`, org, channelID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO channel_policy_assignments(org_id,channel_account_id,handling_policy_id,is_default,assigned_by) VALUES($1::uuid,$2::uuid,$3::uuid,true,$4::uuid) ON CONFLICT(channel_account_id,handling_policy_id) DO UPDATE SET is_default=true,assigned_by=EXCLUDED.assigned_by`, org, channelID, policyID, actor)
		return err
	})
}

func toKnownAnswers(in []PolicyAnswer) []KnownAnswer {
	out := make([]KnownAnswer, len(in))
	for i, a := range in {
		out[i] = KnownAnswer{Name: a.Name, Phrases: a.Phrases, Reply: a.Reply}
	}
	return out
}

func UniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
