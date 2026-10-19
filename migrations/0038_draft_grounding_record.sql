-- Each draft records how its reply was composed and checked: the segments the
-- model wrote, every finding and check, the verifier's verdicts and why the
-- reply was held. It is what a reviewer reads to trust or correct a draft.
ALTER TABLE public.drafts
    ADD COLUMN grounding jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT drafts_grounding_check CHECK (jsonb_typeof(grounding) = 'object');
