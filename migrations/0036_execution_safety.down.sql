CREATE OR REPLACE FUNCTION workflow_versions_protect_published() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='UPDATE' AND OLD.status IN ('published','retired') THEN
        IF OLD.status='retired' OR NEW.status NOT IN ('published','retired') OR NEW.definition IS DISTINCT FROM OLD.definition OR NEW.checksum IS DISTINCT FROM OLD.checksum OR NEW.version IS DISTINCT FROM OLD.version OR NEW.workflow_id IS DISTINCT FROM OLD.workflow_id OR NEW.published_by IS DISTINCT FROM OLD.published_by OR NEW.published_at IS DISTINCT FROM OLD.published_at THEN
            RAISE EXCEPTION 'published workflow version % is immutable',OLD.id
                USING ERRCODE='check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
DROP TABLE assistant_draft_attempts;
ALTER TABLE workflows DROP COLUMN active_since;
