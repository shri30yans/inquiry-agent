DROP INDEX IF EXISTS public.website_visitors_previous_resume_hash_key;

ALTER TABLE public.website_visitors
    DROP CONSTRAINT IF EXISTS website_visitors_previous_resume_hash_shape,
    DROP CONSTRAINT IF EXISTS website_visitors_resume_generation_positive,
    DROP CONSTRAINT IF EXISTS website_visitors_previous_credential_pair,
    DROP CONSTRAINT IF EXISTS website_visitors_resume_rotation_window,
    DROP CONSTRAINT IF EXISTS website_visitors_distinct_resume_hashes,
    DROP COLUMN IF EXISTS previous_resume_hash,
    DROP COLUMN IF EXISTS previous_valid_until,
    DROP COLUMN IF EXISTS resume_generation;

DROP TABLE IF EXISTS public.website_identity_assertions;
