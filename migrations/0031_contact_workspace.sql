ALTER TABLE customers
    ADD COLUMN tags text[] NOT NULL DEFAULT ARRAY[]::text[],
    ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(custom_fields)='object');

CREATE INDEX customers_org_tags_idx ON customers USING gin (tags);
