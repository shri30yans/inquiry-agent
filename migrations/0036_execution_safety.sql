-- 1. Automations act only on messages received while they are active. A
--    paused automation records when it was resumed so the backlog that
--    arrived while paused is not processed late.
ALTER TABLE workflows ADD COLUMN active_since timestamptz NULL;
UPDATE workflows w SET active_since = v.published_at
FROM workflow_versions v
WHERE v.id = w.current_version_id AND w.status = 'active';

-- 2. Reply-draft attempts that failed, so a message whose model call keeps
--    failing backs off and eventually stops instead of being retried every tick.
CREATE TABLE assistant_draft_attempts (
    source_message_id uuid PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
    org_id            uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    attempts          integer NOT NULL CHECK (attempts > 0),
    last_error        text NOT NULL CHECK (char_length(last_error) <= 500),
    next_attempt_at   timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assistant_draft_attempts_org_idx ON assistant_draft_attempts (org_id);

-- 3. The immutability trigger returned NEW on DELETE, which is NULL, so every
--    delete was silently skipped. Published and retired versions remain
--    immutable and undeletable; drafts can be deleted.
CREATE OR REPLACE FUNCTION workflow_versions_protect_published() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='DELETE' THEN
        IF OLD.status IN ('published','retired') THEN
            RAISE EXCEPTION 'published workflow version % cannot be deleted',OLD.id
                USING ERRCODE='check_violation';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.status IN ('published','retired') THEN
        IF OLD.status='retired' OR NEW.status NOT IN ('published','retired') OR NEW.definition IS DISTINCT FROM OLD.definition OR NEW.checksum IS DISTINCT FROM OLD.checksum OR NEW.version IS DISTINCT FROM OLD.version OR NEW.workflow_id IS DISTINCT FROM OLD.workflow_id OR NEW.published_by IS DISTINCT FROM OLD.published_by OR NEW.published_at IS DISTINCT FROM OLD.published_at THEN
            RAISE EXCEPTION 'published workflow version % is immutable',OLD.id
                USING ERRCODE='check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
