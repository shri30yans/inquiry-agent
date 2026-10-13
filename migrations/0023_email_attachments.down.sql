DROP TABLE message_attachments;
ALTER TABLE messages DROP CONSTRAINT messages_id_org_key;
ALTER TABLE conversations DROP CONSTRAINT conversations_id_org_key;
