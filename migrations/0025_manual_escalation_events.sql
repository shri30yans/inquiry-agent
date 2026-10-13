ALTER TABLE conversation_escalations
    DROP CONSTRAINT conversation_escalations_source_message_key;

CREATE UNIQUE INDEX conversation_escalations_rule_source_key
    ON conversation_escalations (source_message_id)
    WHERE rule_id IS NOT NULL;
