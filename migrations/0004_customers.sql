-- 0004_customers.sql
-- Owns: customer profiles and the identities that resolve an inbound message to
-- a customer.
--
-- Identity matching is the product's quiet correctness problem, so it is
-- modelled rather than coded ad hoc:
--   * a customer is a bundle of verified identities, not a name;
--   * (org_id, kind, normalized_value) is unique, so two customers can never
--     hold the same email address inside one tenant - a duplicate is caught by
--     the database, not by a UI that forgot to check;
--   * merging is a record of an operator's decision: the loser row survives with
--     merged_into set, because a wrong merge must be reversible.
--
-- Display names are deliberately NOT a matching key.

CREATE TABLE customers (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    display_name        text        NOT NULL DEFAULT '',
    company             text        NOT NULL DEFAULT '',
    notes               text        NOT NULL DEFAULT '',
    -- Where the relationship began, for source attribution in insights.
    source_channel      text        NULL CHECK (source_channel IN ('email','whatsapp','manual','import','workflow')),
    status              text        NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active','archived')),
    -- A merged customer keeps its history. Reads that must not resurrect
    -- merged rows filter on merged_into IS NULL.
    merged_into         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    merged_at           timestamptz NULL,
    merge_reason        text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT customers_not_self_merge CHECK (merged_into IS NULL OR merged_into <> id),
    CONSTRAINT customers_merge_is_terminal CHECK (
        (merged_into IS NULL) = (merged_at IS NULL)
    )
);

CREATE INDEX customers_org_status_idx ON customers (org_id, status, updated_at DESC);
CREATE INDEX customers_org_name_idx ON customers (org_id, lower(display_name) text_pattern_ops);

CREATE TRIGGER customers_set_updated_at
    BEFORE UPDATE ON customers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- kind determines how value was normalized:
--   email      lowercased, display name stripped, plus-addressing preserved
--              (a newsletter that replies to an alias is a different identity)
--   phone      E.164 digits only, when normalization succeeds
--   provider_id opaque id from a channel (WhatsApp wa_id, Gmail theme participant)
--   handle     other textual identity
CREATE TABLE customer_identities (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_id         uuid        NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    kind                text        NOT NULL CHECK (kind IN ('email','phone','provider_id','handle')),
    value               text        NOT NULL,
    -- The raw form as it arrived, kept for audit and for re-normalization.
    raw_value           text        NOT NULL,
    channel             text        NULL CHECK (channel IN ('email','whatsapp','manual','import')),
    -- 'system' means this client inferred it from a message header; 'user'
    -- means a human asserted it. Automation may only rely on verified
    -- identities, and confidence alone never verifies one.
    verified_by         text        NOT NULL DEFAULT 'system'
                        CHECK (verified_by IN ('system','user','provider')),
    verified_at         timestamptz NULL,
    confidence          numeric(4,3) NOT NULL DEFAULT 1.000 CHECK (confidence >= 0 AND confidence <= 1),
    first_seen_at       timestamptz NOT NULL DEFAULT now(),
    last_seen_at        timestamptz NOT NULL DEFAULT now(),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT customer_identities_org_kind_value_key UNIQUE (org_id, kind, value),
    CONSTRAINT customer_identities_value_not_blank CHECK (btrim(value) <> ''),
    CONSTRAINT customer_identities_verified_needs_time CHECK (
        verified_by = 'system' OR verified_at IS NOT NULL
    )
);

CREATE INDEX customer_identities_customer_idx ON customer_identities (customer_id);

CREATE TRIGGER customer_identities_set_updated_at
    BEFORE UPDATE ON customer_identities
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every link from a channel identity to a customer, with the evidence that
-- justified it. Multiple identities may point at one customer; the same
-- identity may never point at two customers within one organization, which the
-- unique constraint above already guarantees.
CREATE TABLE customer_identity_evidence (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    identity_id         uuid        NOT NULL REFERENCES customer_identities(id) ON DELETE CASCADE,
    -- 'header_match', 'explicit_claim', 'human_confirmation', 'merge' - enough
    -- for an operator to judge whether a match was sound.
    kind                text        NOT NULL,
    detail              text        NOT NULL DEFAULT '',
    -- What caused this evidence: a message, a merge, an operator action.
    source_type         text        NULL,
    source_id           uuid        NULL,
    created_by          text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT customer_identity_evidence_kind_length CHECK (char_length(kind) <= 100)
);

CREATE INDEX customer_identity_evidence_identity_idx ON customer_identity_evidence (identity_id, created_at DESC);
