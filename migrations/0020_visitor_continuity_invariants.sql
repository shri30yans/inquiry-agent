-- Keep credential rotation states valid even if a future write path is added.
-- Migration 0017 remains immutable; these constraints tighten its visitor rows.
ALTER TABLE public.website_visitors
    ADD CONSTRAINT website_visitors_resume_generation_positive CHECK (resume_generation >= 1),
    ADD CONSTRAINT website_visitors_previous_credential_pair CHECK (
        (previous_resume_hash IS NULL) = (previous_valid_until IS NULL)
    ),
    ADD CONSTRAINT website_visitors_distinct_resume_hashes CHECK (
        previous_resume_hash IS NULL OR previous_resume_hash <> resume_hash
    );
