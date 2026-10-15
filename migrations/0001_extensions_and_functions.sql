-- PostgreSQL extensions and trigger functions shared by the domain schema.
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE FUNCTION public.audit_events_is_append_only() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only; % is not permitted', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE FUNCTION public.knowledge_items_build_search_vector() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.search_tsv :=
        setweight(to_tsvector('simple',coalesce(NEW.title,'')),'A') ||
        setweight(to_tsvector('simple',coalesce(NEW.body,'')),'B') ||
        setweight(to_tsvector('simple',array_to_string(coalesce(NEW.tags,ARRAY[]::text[]),' ')),'C');
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.workflow_versions_protect_published() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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
