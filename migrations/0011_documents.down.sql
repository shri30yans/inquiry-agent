-- 0011_documents.down.sql
ALTER TABLE documents DROP CONSTRAINT IF EXISTS documents_current_version_fk;
DROP TABLE IF EXISTS document_versions;
DROP FUNCTION IF EXISTS document_versions_are_immutable();
DROP TRIGGER IF EXISTS documents_set_updated_at ON documents;
DROP TABLE IF EXISTS documents;
