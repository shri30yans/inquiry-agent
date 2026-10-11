-- 0001_identity.down.sql
DROP TRIGGER IF EXISTS audit_events_reject_mutation ON audit_events;
DROP FUNCTION IF EXISTS audit_events_is_append_only();
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS auth_sessions;
DROP TRIGGER IF EXISTS organization_memberships_set_updated_at ON organization_memberships;
DROP TABLE IF EXISTS organization_memberships;
DROP TRIGGER IF EXISTS users_set_updated_at ON users;
DROP TABLE IF EXISTS users;
DROP TRIGGER IF EXISTS organizations_set_updated_at ON organizations;
DROP TABLE IF EXISTS organizations;
DROP FUNCTION IF EXISTS set_updated_at();
-- Extensions stay: dropping citext/pgcrypto would break other schemas sharing
-- this database, and they hold no tenant data.
