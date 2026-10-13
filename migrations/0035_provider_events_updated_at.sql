-- provider_events has carried a set_updated_at trigger since 0003 without the
-- column it assigns, so every status update failed and rolled back the
-- transaction that ingested the event. Add the column the trigger expects;
-- it also records when an event last changed processing state.
ALTER TABLE provider_events ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
