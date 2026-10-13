DROP INDEX IF EXISTS drafts_source_message_key;
ALTER TABLE drafts DROP COLUMN IF EXISTS source_message_id;
DROP TRIGGER IF EXISTS assistant_settings_set_updated_at ON assistant_settings;
DROP TABLE IF EXISTS assistant_settings;
