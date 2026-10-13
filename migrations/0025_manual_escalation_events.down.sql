DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM conversation_escalations
        GROUP BY source_message_id
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'cannot restore one-escalation-per-message constraint while multiple escalation events exist';
    END IF;
END;
$$;

DROP INDEX conversation_escalations_rule_source_key;

ALTER TABLE conversation_escalations
    ADD CONSTRAINT conversation_escalations_source_message_key UNIQUE (source_message_id);
