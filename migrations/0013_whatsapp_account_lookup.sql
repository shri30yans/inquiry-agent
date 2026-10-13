-- A webhook contains a provider phone_number_id, not our internal account id.
-- It must resolve to at most one tenant before an event can be persisted.
CREATE UNIQUE INDEX channel_accounts_whatsapp_phone_number_id_key
    ON channel_accounts ((settings->>'phone_number_id'))
    WHERE channel = 'whatsapp'
      AND provider = 'whatsapp_cloud'
      AND settings ? 'phone_number_id';
