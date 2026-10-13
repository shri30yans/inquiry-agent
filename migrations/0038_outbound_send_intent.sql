-- An outbound reply is recorded as 'queued' before the provider is called, so
-- a crash after the provider accepts it still leaves a row to reconcile, and
-- the browser's client_request_id makes a repeated submission return the
-- original outcome instead of messaging the customer twice.
ALTER TABLE messages ADD COLUMN client_request_id uuid NULL;
CREATE UNIQUE INDEX messages_client_request_key ON messages (org_id, client_request_id)
    WHERE client_request_id IS NOT NULL;
CREATE INDEX messages_queued_idx ON messages (created_at)
    WHERE direction = 'outbound' AND delivery_status = 'queued';
