package agents

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const agentStateSelect = `SELECT a.id::text,a.name,a.instructions,a.safety_rules,a.revision,
	COALESCE((SELECT x.version FROM agent_activations x WHERE x.org_id=a.org_id AND x.agent_id=a.id ORDER BY x.activated_at DESC,x.id DESC LIMIT 1),0),a.qualification_fields
	FROM agents a`

func (r *PostgresRepository) ListAgents(ctx context.Context, org string) ([]AgentState, error) {
	rows, err := r.q.Query(ctx, agentStateSelect+` WHERE a.org_id=$1::uuid ORDER BY a.created_at,a.id`, org)
	if err != nil {
		return nil, fmt.Errorf("agents: list Agents: %w", err)
	}
	defer rows.Close()
	items := make([]AgentState, 0)
	for rows.Next() {
		var item AgentState
		var fields []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Instructions, &item.SafetyRules, &item.Revision, &item.ActiveVersion, &fields); err != nil {
			return nil, fmt.Errorf("agents: scan Agent: %w", err)
		}
		if err := json.Unmarshal(fields, &item.QualificationFields); err != nil {
			return nil, fmt.Errorf("agents: decode qualification fields: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) GetAgent(ctx context.Context, org, id string) (AgentState, error) {
	var item AgentState
	var fields []byte
	err := r.q.QueryRow(ctx, agentStateSelect+` WHERE a.org_id=$1::uuid AND a.id=$2::uuid`, org, id).
		Scan(&item.ID, &item.Name, &item.Instructions, &item.SafetyRules, &item.Revision, &item.ActiveVersion, &fields)
	if err == nil {
		err = json.Unmarshal(fields, &item.QualificationFields)
	}
	return item, err
}

func (r *PostgresRepository) CreateAgent(ctx context.Context, org, actor, name, guidance, safety string, fields []QualificationField) (AgentState, error) {
	qualificationFields, err := json.Marshal(fields)
	if err != nil {
		return AgentState{}, err
	}
	var id string
	err = r.q.QueryRow(ctx, `INSERT INTO agents(org_id,name,instructions,safety_rules,updated_by,qualification_fields)
		VALUES($1::uuid,$2,$3,$4,NULLIF($5,'')::uuid,$6::jsonb) RETURNING id::text`, org, name, guidance, safety, actor, string(qualificationFields)).Scan(&id)
	if err != nil {
		return AgentState{}, err
	}
	return r.GetAgent(ctx, org, id)
}

func (r *PostgresRepository) UpdateAgent(ctx context.Context, org, id, actor string, revision int64, name, guidance, safety string, fields []QualificationField) (AgentState, error) {
	qualificationFields, err := json.Marshal(fields)
	if err != nil {
		return AgentState{}, err
	}
	result, err := r.q.Exec(ctx, `UPDATE agents SET name=$3,instructions=$4,safety_rules=$5,updated_by=NULLIF($6,'')::uuid,qualification_fields=$7::jsonb
		WHERE org_id=$1::uuid AND id=$2::uuid AND revision=$8`, org, id, name, guidance, safety, actor, string(qualificationFields), revision)
	if err != nil {
		return AgentState{}, err
	}
	if result.RowsAffected() == 0 {
		var exists bool
		if err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agents WHERE org_id=$1::uuid AND id=$2::uuid)`, org, id).Scan(&exists); err != nil {
			return AgentState{}, err
		}
		if exists {
			return AgentState{}, ErrAgentRevisionConflict
		}
		return AgentState{}, pgx.ErrNoRows
	}
	return r.GetAgent(ctx, org, id)
}

func (r *PostgresRepository) PublishAgent(ctx context.Context, org, id, actor string, revision int64) (int64, error) {
	var version int64
	allowedTools, err := json.Marshal(runtime.DefaultToolNames())
	if err != nil {
		return 0, fmt.Errorf("agents: encode default tools: %w", err)
	}
	err = r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var name, guidance, safety string
		var qualificationFields []byte
		var current int64
		if err := tx.QueryRow(ctx, `SELECT name,instructions,safety_rules,revision,qualification_fields FROM agents
			WHERE org_id=$1::uuid AND id=$2::uuid FOR UPDATE`, org, id).Scan(&name, &guidance, &safety, &current, &qualificationFields); err != nil {
			return err
		}
		if current != revision {
			return ErrAgentRevisionConflict
		}
		if validateAgentDraft(name, guidance, safety) != nil || guidance == "" {
			return ErrAgentNotPublishable
		}
		knowledge := `COALESCE((SELECT jsonb_agg(jsonb_build_object('id',k.id::text,'version',k.version) ORDER BY k.id)
			FROM knowledge_items k WHERE k.org_id=$1::uuid AND k.status='published' AND (k.expires_at IS NULL OR k.expires_at>now())), '[]'::jsonb)`
		if err := tx.QueryRow(ctx, `SELECT v.version FROM agent_versions v
			JOIN LATERAL (SELECT version FROM agent_activations x WHERE x.org_id=v.org_id AND x.agent_id=v.agent_id ORDER BY x.activated_at DESC,x.id DESC LIMIT 1) active ON active.version=v.version
			WHERE v.org_id=$1::uuid AND v.agent_id=$2::uuid AND v.version=(SELECT max(version) FROM agent_versions WHERE org_id=$1::uuid AND agent_id=$2::uuid)
			AND v.name=$3 AND v.instructions=$4 AND v.safety_rules=$5
			AND v.allowed_tools=$6::jsonb AND v.qualification_fields=$7::jsonb
			AND v.knowledge_versions=`+knowledge,
			org, id, name, guidance, safety, string(allowedTools), string(qualificationFields)).Scan(&version); err == nil {
			return nil
		} else if !db.IsNotFound(err) {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO agent_versions(org_id,agent_id,version,name,instructions,safety_rules,knowledge_versions,authored_by,allowed_tools,qualification_fields)
			SELECT $1::uuid,$2::uuid,COALESCE(max(version),0)+1,$3,$4,$5,`+knowledge+`,NULLIF($6,'')::uuid,$7::jsonb,$8::jsonb
			FROM agent_versions WHERE org_id=$1::uuid AND agent_id=$2::uuid RETURNING version`, org, id, name, guidance, safety, actor, string(allowedTools), string(qualificationFields)).Scan(&version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO agent_activations(org_id,agent_id,version,activated_by) VALUES($1::uuid,$2::uuid,$3,NULLIF($4,'')::uuid)`, org, id, version, actor)
		return err
	})
	return version, err
}

func (r *PostgresRepository) RollbackAgent(ctx context.Context, org, id, actor string, version int64) error {
	return r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM agents WHERE org_id=$1::uuid AND id=$2::uuid FOR UPDATE`, org, id).Scan(new(string)); err != nil {
			return err
		}
		var active int64
		if err := tx.QueryRow(ctx, `SELECT version FROM agent_versions WHERE org_id=$1::uuid AND agent_id=$2::uuid AND version=$3`, org, id, version).Scan(new(int64)); err != nil {
			return err
		}
		activeErr := tx.QueryRow(ctx, `SELECT version FROM agent_activations WHERE org_id=$1::uuid AND agent_id=$2::uuid ORDER BY activated_at DESC,id DESC LIMIT 1`, org, id).Scan(&active)
		if activeErr != nil && !db.IsNotFound(activeErr) {
			return activeErr
		}
		if activeErr == nil && active == version {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO agent_activations(org_id,agent_id,version,activated_by) VALUES($1::uuid,$2::uuid,$3,NULLIF($4,'')::uuid)`, org, id, version, actor)
		return err
	})
}

func (r *PostgresRepository) AgentVersions(ctx context.Context, org, id string) ([]AgentVersion, error) {
	rows, err := r.q.Query(ctx, `WITH active AS (
		SELECT version FROM agent_activations WHERE org_id=$1::uuid AND agent_id=$2::uuid ORDER BY activated_at DESC,id DESC LIMIT 1
	)
	SELECT v.version,v.name,v.instructions,v.safety_rules,v.knowledge_versions,v.allowed_tools,v.qualification_fields,COALESCE(u.display_name,''),v.published_at,(v.version=active.version)
	FROM agent_versions v LEFT JOIN users u ON u.id=v.authored_by CROSS JOIN active
	WHERE v.org_id=$1::uuid AND v.agent_id=$2::uuid ORDER BY v.version DESC`, org, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AgentVersion, 0)
	for rows.Next() {
		var item AgentVersion
		var fields []byte
		if err := rows.Scan(&item.Version, &item.Name, &item.Instructions, &item.SafetyRules, &item.Knowledge, &item.AllowedTools, &fields, &item.Author, &item.PublishedAt, &item.Active); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(fields, &item.QualificationFields); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) ActiveAgentVersion(ctx context.Context, org, id string) (AgentVersion, error) {
	var item AgentVersion
	var qualificationFields []byte
	err := r.q.QueryRow(ctx, `SELECT v.version,v.name,v.instructions,v.safety_rules,v.knowledge_versions,v.allowed_tools,v.qualification_fields
		FROM agent_versions v JOIN LATERAL (
			SELECT version FROM agent_activations WHERE org_id=$1::uuid AND agent_id=$2::uuid ORDER BY activated_at DESC,id DESC LIMIT 1
		) active ON active.version=v.version
		WHERE v.org_id=$1::uuid AND v.agent_id=$2::uuid`, org, id).
		Scan(&item.Version, &item.Name, &item.Instructions, &item.SafetyRules, &item.Knowledge, &item.AllowedTools, &qualificationFields)
	if err == nil {
		err = json.Unmarshal(qualificationFields, &item.QualificationFields)
	}
	return item, err
}

var _ AgentStore = (*PostgresRepository)(nil)
