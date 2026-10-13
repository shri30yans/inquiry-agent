CREATE INDEX transactional_email_outbox_expired_lease_idx
    ON transactional_email_outbox (lease_until)
    WHERE status = 'processing';
