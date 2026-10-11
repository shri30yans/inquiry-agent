-- 0005_inbox.sql
-- Owns: normalized conversations, messages, attachments, assignment and
-- internal notes across channels.
--
-- The inbox is channel-neutral. Email and WhatsApp rows share these tables and
-- differ only through channel, provider identifiers and the reply semantics the
-- adapter owns. Threading is stored explicitly (internet_message_id /
-- in_reply_to / references) because reconstructing it later from subjects is
-- unreliable and unrecoverable once headers are dropped.
--
-- Outbound delivery_status distinguishes "the provider accepted it" from "a
-- mailbox somewhere displayed it". Those are different claims and the product
-- may only make the one it has evidence for.

CREATE TABLE conversations (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    account_id          uuid        NOT NULL REFERENCES channel_accounts(id) ON DELETE CASCADE,
    channel             text        NOT NULL CHECK (channel IN ('email','whatsapp')),
    -- Provider's own thread id (Gmail threadId, WhatsApp thread). NULL for
    -- IMAP, where threads are reconstructed from references.
    provider_thread_id  text        NULL,
    subject             text        NOT NULL DEFAULT '',
    customer_id         uuid        NULL REFERENCES customers(id) ON DELETE SET NULL,
    status              text        NOT NULL DEFAULT 'open'
                        CHECK (status IN ('open','waiting_customer','pending_approval','needs_attention','resolved','archived')),
    -- The human who is answerable for it. NULL means unclaimed, which the inbox
    -- shows explicitly rather than implying the assistant owns it.
    assignee_user_id    uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    -- Set when a human takes over: the assistant must stop acting on the
    -- conversation, and this flag is what the workflow engine checks.
    human_takeover      boolean     NOT NULL DEFAULT false,
    unread_count        integer     NOT NULL DEFAULT 0 CHECK (unread_count >= 0),
    message_count       integer     NOT NULL DEFAULT 0 CHECK (message_count >= 0),
    last_message_at     timestamptz NULL,
    first_inbound_at    timestamptz NULL,
    resolved_at         timestamptz NULL,
    -- Operator-facing label chosen from the org's own vocabulary.
    label               text        NULL,
    snoozed_until       timestamptz NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversations_provider_thread_key UNIQUE (account_id, provider_thread_id),
    CONSTRAINT conversations_resolve_is_terminal CHECK (
        (status = 'resolved') = (resolved_at IS NOT NULL)
    )
);

CREATE INDEX conversations_queue_idx ON conversations (org_id, status, last_message_at DESC);
CREATE INDEX conversations_customer_idx ON conversations (org_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX conversations_snooze_idx ON conversations (snoozed_until) WHERE snoozed_until IS NOT NULL;

CREATE TRIGGER conversations_set_updated_at
    BEFORE UPDATE ON conversations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE messages (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                  uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id         uuid        NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    account_id              uuid        NOT NULL REFERENCES channel_accounts(id) ON DELETE CASCADE,
    direction               text        NOT NULL CHECK (direction IN ('inbound','outbound')),
    channel                 text        NOT NULL CHECK (channel IN ('email','whatsapp')),
    -- Provider-side identifier. For IMAP this is 'uidvalidity:uid', which is
    -- only meaningful together, and that is exactly why it is stored as one
    -- composite string: a UID alone is not an identity.
    provider_message_id     text        NULL,
    -- RFC 5322 Message-ID including angle brackets, as it appeared on the wire.
    internet_message_id     text        NULL,
    in_reply_to             text        NULL,
    -- `references` is a reserved word in PostgreSQL, so the column is named
    -- thread_references rather than quoted everywhere it is used. Values are the
    -- RFC 5322 References chain, oldest first.
    thread_references       text[]      NOT NULL DEFAULT ARRAY[]::text[],
    -- Header subset needed to reply correctly and to debug a provider:
    -- From, To, Cc, Bcc, Date, Message-ID, In-Reply-To, References,
    -- Reply-To, List-Id, Auto-Submitted, X-Virus-Scanned. Nothing else.
    headers                 jsonb       NOT NULL DEFAULT '{}'::jsonb,
    from_addr               citext      NULL,
    from_name               text        NOT NULL DEFAULT '',
    to_addrs                citext[]    NOT NULL DEFAULT ARRAY[]::citext[],
    cc_addrs                citext[]    NOT NULL DEFAULT ARRAY[]::citext[],
    subject                 text        NOT NULL DEFAULT '',
    body_text               text        NOT NULL DEFAULT '',
    body_html               text        NULL,
    -- True when the stored body is a bounded excerpt, so an agent cannot claim
    -- to have read something that was truncated during fetch.
    body_truncated          boolean     NOT NULL DEFAULT false,
    text_truncated_at       integer     NULL CHECK (text_truncated_at IS NULL OR text_truncated_at >= 0),
    -- Inbound messages have no delivery state; outbound ones must always have
    -- one, and 'unknown' is a real, permanent possibility, not a placeholder.
    delivery_status         text        NULL CHECK (delivery_status IN (
                                'queued','submitted','accepted_by_provider','delivered',
                                'read','bounced','failed','unknown'
                            )),
    delivery_detail         text        NULL,
    delivery_checked_at     timestamptz NULL,
    -- The send may have been accepted even though the call timed out. That row
    -- must be reconciled against the Sent mailbox before anything retries.
    reconcile_required      boolean     NOT NULL DEFAULT false,
    provider_error_code     text        NULL,
    -- Every AI-composed message is labelled. A business owner must never have
    -- to guess whether the assistant said something their staff did.
    ai_generated            boolean     NOT NULL DEFAULT false,
    agent_run_id            uuid        NULL,
    workflow_step_run_id    uuid        NULL,
    sent_at                 timestamptz NOT NULL,
    received_at             timestamptz NOT NULL DEFAULT now(),
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT messages_provider_id_key UNIQUE (account_id, provider_message_id),
    CONSTRAINT messages_outbound_has_status CHECK (
        direction <> 'outbound' OR delivery_status IS NOT NULL
    ),
    CONSTRAINT messages_inbound_has_no_status CHECK (
        direction <> 'inbound' OR delivery_status IS NULL
    )
);

CREATE INDEX messages_conversation_idx ON messages (conversation_id, sent_at);
CREATE INDEX messages_org_time_idx ON messages (org_id, received_at DESC);
CREATE INDEX messages_thread_lookup_idx ON messages (org_id, internet_message_id) WHERE internet_message_id IS NOT NULL;
CREATE INDEX messages_reconcile_idx ON messages (received_at) WHERE reconcile_required;

CREATE TRIGGER messages_set_updated_at
    BEFORE UPDATE ON messages
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE message_attachments (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    message_id          uuid        NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    file_asset_id       uuid        NULL REFERENCES file_assets(id) ON DELETE SET NULL,
    filename            text        NOT NULL,
    content_type        text        NOT NULL DEFAULT 'application/octet-stream',
    size_bytes          bigint      NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    -- Fetching an attachment can fail after the message row exists; that is a
    -- visible state, not a silent missing file.
    fetch_status        text        NOT NULL DEFAULT 'stored'
                        CHECK (fetch_status IN ('pending','stored','failed','too_large','skipped')),
    fetch_error         text        NULL,
    inline_display      boolean     NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT message_attachments_message_name_key UNIQUE (message_id, filename, content_type),
    CONSTRAINT message_attachments_stored_needs_asset CHECK (
        fetch_status <> 'stored' OR file_asset_id IS NOT NULL
    )
);

CREATE INDEX message_attachments_asset_idx ON message_attachments (file_asset_id) WHERE file_asset_id IS NOT NULL;

CREATE TRIGGER message_attachments_set_updated_at
    BEFORE UPDATE ON message_attachments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Assignment history. conversations.assignee_user_id is the current answer;
-- this table is how an operator explains "who had this and when".
CREATE TABLE conversation_assignments (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id     uuid        NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    assigned_to         uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    assigned_by         uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    reason              text        NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX conversation_assignments_conversation_idx ON conversation_assignments (conversation_id, created_at DESC);

-- Internal notes: never sent, never mixed into customer-visible content, and
-- therefore never eligible as an outbound draft source without an explicit
-- human action.
CREATE TABLE conversation_notes (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    conversation_id     uuid        NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    author_user_id      uuid        NULL REFERENCES users(id) ON DELETE SET NULL,
    body                text        NOT NULL CHECK (btrim(body) <> ''),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    edited_at           timestamptz NULL
);

CREATE INDEX conversation_notes_conversation_idx ON conversation_notes (conversation_id, created_at);

CREATE TRIGGER conversation_notes_set_updated_at
    BEFORE UPDATE ON conversation_notes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
