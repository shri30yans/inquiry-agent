DROP INDEX customers_org_tags_idx;
ALTER TABLE customers DROP COLUMN custom_fields,DROP COLUMN tags;
