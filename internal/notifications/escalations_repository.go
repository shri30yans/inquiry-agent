package notifications

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type repository struct{ database *db.DB }

func (r repository) notifyOverdueEscalations(ctx context.Context) (int64, error) {
	var created int64
	err := r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if _, err := tx.Exec(ctx, `UPDATE conversation_escalations e SET sla_notified_at=now() FROM conversations c WHERE c.id=e.conversation_id AND c.org_id=e.org_id AND e.sla_due_at<=now() AND e.sla_notified_at IS NULL AND c.status IN ('resolved','archived')`); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `WITH due AS (
			UPDATE conversation_escalations e
			SET sla_notified_at=now()
			FROM conversations c
			WHERE c.id=e.conversation_id AND c.org_id=e.org_id
			  AND e.sla_due_at<=now() AND e.sla_notified_at IS NULL
			  AND c.status NOT IN ('resolved','archived')
			RETURNING e.org_id,e.conversation_id
		), recipients AS (
			SELECT due.org_id,due.conversation_id,c.subject,m.user_id
			FROM due JOIN conversations c ON c.id=due.conversation_id AND c.org_id=due.org_id
			JOIN LATERAL (
				SELECT member.user_id
				FROM organization_memberships member
				JOIN users u ON u.id=member.user_id AND u.status='active'
				WHERE member.org_id=due.org_id AND member.status='active'
				  AND (member.user_id=c.assignee_user_id OR (
					NOT EXISTS (
						SELECT 1 FROM organization_memberships assigned
						JOIN users assigned_user ON assigned_user.id=assigned.user_id AND assigned_user.status='active'
						WHERE assigned.org_id=due.org_id AND assigned.user_id=c.assignee_user_id AND assigned.status='active'
					)
					AND member.role IN ('owner','admin')
				  ))
			) m ON true
		)
		INSERT INTO notifications(org_id,user_id,conversation_id,notification_key,title,body)
		SELECT org_id,user_id,conversation_id,'escalation_sla:'||conversation_id::text,
			'SLA missed',left(COALESCE(NULLIF(trim(subject),''),'Conversation')||' passed its response SLA.',1000)
		FROM recipients
		ON CONFLICT(org_id,user_id,notification_key) DO NOTHING`)
		if err != nil {
			return err
		}
		created = result.RowsAffected()
		return nil
	})
	return created, err
}
