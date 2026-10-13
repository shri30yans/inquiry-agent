DROP TABLE notifications;
DROP INDEX conversation_escalations_sla_due_idx;
ALTER TABLE conversation_escalations
    DROP COLUMN sla_notified_at,
    DROP COLUMN sla_due_at;
ALTER TABLE escalation_rules DROP COLUMN sla_minutes;
