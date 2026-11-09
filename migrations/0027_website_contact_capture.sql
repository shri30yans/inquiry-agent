ALTER TABLE public.messages
    DROP CONSTRAINT messages_direction_check,
    ADD CONSTRAINT messages_direction_check CHECK (direction = ANY (ARRAY['inbound'::text, 'outbound'::text, 'system'::text])),
    ADD COLUMN kind text NOT NULL DEFAULT 'message',
    ADD CONSTRAINT messages_kind_check CHECK (kind = ANY (ARRAY['message'::text, 'contact_request'::text])),
    ADD CONSTRAINT messages_contact_request_kind_check CHECK ((kind = 'message' AND direction <> 'system') OR (kind = 'contact_request' AND direction = 'system'));

ALTER TABLE public.website_visitors
    ADD COLUMN contact_capture_status text NOT NULL DEFAULT 'not_requested',
    ADD COLUMN contact_capture_message_id uuid,
    ADD CONSTRAINT website_visitors_contact_capture_status_check CHECK (contact_capture_status = ANY (ARRAY['not_requested'::text, 'requested'::text, 'answered'::text, 'skipped'::text])),
    ADD CONSTRAINT website_visitors_contact_capture_message_state_check CHECK ((contact_capture_status = ANY (ARRAY['requested'::text, 'answered'::text, 'skipped'::text])) = (contact_capture_message_id IS NOT NULL)),
    ADD CONSTRAINT website_visitors_contact_capture_message_fkey FOREIGN KEY (contact_capture_message_id) REFERENCES public.messages(id);

CREATE FUNCTION public.enforce_website_contact_capture_transition() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.contact_capture_status = OLD.contact_capture_status
       AND NEW.contact_capture_message_id IS NOT DISTINCT FROM OLD.contact_capture_message_id THEN
        RETURN NEW;
    END IF;
    IF OLD.contact_capture_status = 'not_requested'
       AND NEW.contact_capture_status = 'requested'
       AND OLD.contact_capture_message_id IS NULL
       AND NEW.contact_capture_message_id IS NOT NULL THEN
        RETURN NEW;
    END IF;
    IF OLD.contact_capture_status = 'requested'
       AND NEW.contact_capture_status IN ('answered', 'skipped')
       AND NEW.contact_capture_message_id = OLD.contact_capture_message_id THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'invalid website contact capture transition' USING ERRCODE = '23514';
END;
$$;
CREATE TRIGGER website_contact_capture_transition
    BEFORE UPDATE OF contact_capture_status, contact_capture_message_id ON public.website_visitors
    FOR EACH ROW EXECUTE FUNCTION public.enforce_website_contact_capture_transition();

ALTER TABLE public.customer_identities
    DROP CONSTRAINT customer_identities_verified_by_check,
    ADD CONSTRAINT customer_identities_verified_by_check CHECK (verified_by = ANY (ARRAY['system'::text, 'user'::text, 'provider'::text, 'verified_by_site'::text, 'self-reported'::text])),
    DROP CONSTRAINT customer_identities_verified_needs_time,
    ADD CONSTRAINT customer_identities_verified_needs_time CHECK ((verified_by = ANY (ARRAY['system'::text, 'self-reported'::text])) OR verified_at IS NOT NULL);
