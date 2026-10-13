DROP INDEX messages_queued_idx;
DROP INDEX messages_client_request_key;
ALTER TABLE messages DROP COLUMN client_request_id;
