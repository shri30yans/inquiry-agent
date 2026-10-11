-- 0005_inbox.down.sql
DROP TRIGGER IF EXISTS conversation_notes_set_updated_at ON conversation_notes;
DROP TABLE IF EXISTS conversation_notes;
DROP TABLE IF EXISTS conversation_assignments;
DROP TRIGGER IF EXISTS message_attachments_set_updated_at ON message_attachments;
DROP TABLE IF EXISTS message_attachments;
DROP TRIGGER IF EXISTS messages_set_updated_at ON messages;
DROP TABLE IF EXISTS messages;
DROP TRIGGER IF EXISTS conversations_set_updated_at ON conversations;
DROP TABLE IF EXISTS conversations;
