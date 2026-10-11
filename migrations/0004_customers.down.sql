-- 0004_customers.down.sql
DROP TABLE IF EXISTS customer_identity_evidence;
DROP TRIGGER IF EXISTS customer_identities_set_updated_at ON customer_identities;
DROP TABLE IF EXISTS customer_identities;
DROP TRIGGER IF EXISTS customers_set_updated_at ON customers;
DROP TABLE IF EXISTS customers;
