package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

type emailSyncResponse struct {
	Fetched    int `json:"fetched"`
	Created    int `json:"created"`
	Duplicates int `json:"duplicates"`
}

type channelResponse struct {
	ID           string          `json:"id"`
	Channel      string          `json:"channel"`
	Provider     string          `json:"provider"`
	Status       string          `json:"status"`
	Name         string          `json:"name"`
	Address      string          `json:"address"`
	Capabilities json.RawMessage `json:"capabilities"`
	CreatedAt    time.Time       `json:"created_at"`
	InboxStatus  string          `json:"inbox_status"`
	OutboxStatus string          `json:"outbox_status"`
	EmailSetup   *email.Setup    `json:"email_setup,omitempty"`
	Settings     json.RawMessage `json:"settings,omitempty"`
}

func (s *Server) verifyChannel(w http.ResponseWriter, r *http.Request, org, id string) {
	part := r.URL.Query().Get("part")
	var channel, provider, address string
	var raw []byte
	err := s.q.QueryRow(r.Context(), `SELECT channel,provider,from_address::text,settings FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid`, id, org).Scan(&channel, &provider, &address, &raw)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var detail error
	if channel == "email" {
		if part != "" && part != "inbox" && part != "outbox" {
			writeError(w, http.StatusBadRequest, "part must be inbox or outbox")
			return
		}
		raw, err = email.NormalizeSettings(provider, raw)
		if err == nil {
			adapter, e := email.ForProviderWithDeps(provider, s.emailDeps)
			if e != nil {
				detail = e
			} else {
				creds, e := s.emailCredentials(r.Context(), id)
				if e != nil {
					detail = e
				} else if part == "inbox" {
					if tester, ok := adapter.(email.InboxConnectionTester); ok {
						detail = tester.TestInboxConnection(r.Context(), email.Account{ID: id, OrgID: org, Provider: provider, Address: address, Settings: raw}, creds)
					} else {
						detail = errors.New("provider does not support inbox verification")
					}
				} else if part == "outbox" {
					if tester, ok := adapter.(email.OutboxConnectionTester); ok {
						detail = tester.TestOutboxConnection(r.Context(), email.Account{ID: id, OrgID: org, Provider: provider, Address: address, Settings: raw}, creds)
					} else {
						detail = errors.New("provider does not support outbox verification")
					}
				} else {
					if tester, ok := adapter.(email.ConnectionTester); ok {
						detail = tester.TestConnectionWithCredentials(r.Context(), email.Account{ID: id, OrgID: org, Provider: provider, Address: address, Settings: raw}, creds)
					} else {
						detail = errors.New("provider does not support connection verification")
					}
				}
			}
		} else {
			detail = err
		}
	} else {
		adapter, e := messaging.ForProviderWithDeps(provider, messaging.Deps{Clock: clock.Real{}, Log: s.log})
		if e != nil {
			detail = e
		} else if tester, ok := adapter.(messaging.ConnectionTester); !ok {
			detail = errors.New("provider does not support connection verification")
		} else {
			creds, e := s.whatsAppCredentials(r.Context(), id)
			if e != nil {
				detail = e
			} else {
				detail = tester.TestConnectionWithCredentials(r.Context(), messaging.Account{ID: id, OrgID: org, Provider: provider, Address: address, Settings: raw}, creds)
			}
		}
	}
	if detail != nil {
		if channel == "email" && part == "outbox" {
			_, _ = s.q.Exec(r.Context(), `UPDATE channel_accounts SET outbox_status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`, id, secrets.Redact(detail.Error()), org)
		} else if channel == "email" && part == "inbox" {
			_, _ = s.q.Exec(r.Context(), `UPDATE channel_accounts SET inbox_status='needs_attention',status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`, id, secrets.Redact(detail.Error()), org)
		} else {
			_, _ = s.q.Exec(r.Context(), `UPDATE channel_accounts SET status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`, id, secrets.Redact(detail.Error()), org)
		}
		writeError(w, 422, secrets.Redact(detail.Error()))
		return
	}
	var updateErr error
	if channel == "email" && part == "inbox" {
		_, updateErr = s.q.Exec(r.Context(), `UPDATE channel_accounts SET inbox_status='connected',status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	} else if channel == "email" && part == "outbox" {
		_, updateErr = s.q.Exec(r.Context(), `UPDATE channel_accounts SET outbox_status='connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	} else if channel == "email" {
		_, updateErr = s.q.Exec(r.Context(), `UPDATE channel_accounts SET inbox_status='connected',outbox_status='connected',status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	} else {
		_, updateErr = s.q.Exec(r.Context(), `UPDATE channel_accounts SET status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	}
	if updateErr != nil {
		s.serverError(w, r, updateErr)
		return
	}
	writeJSON(w, 200, channelVerificationResponse{Status: "connected", Part: part})
}
func (s *Server) syncEmail(w http.ResponseWriter, r *http.Request, org, id string) {
	result, err := s.emailSync.SyncAccount(r.Context(), org, id)
	switch {
	case errors.Is(err, inbox.ErrSyncInProgress):
		writeError(w, http.StatusConflict, "a sync for this inbox is already running; new mail will appear when it finishes")
		return
	case errors.Is(err, inbox.ErrAccountNotSyncable):
		writeError(w, http.StatusConflict, "this inbox is not connected for receiving; link and verify it in Channels")
		return
	case err != nil:
		s.logError(r.Context(), "email sync failed", "account_id", id, "error", err)
		writeError(w, http.StatusBadGateway, "the mail server could not be reached or rejected the sync; check the inbox connection")
		return
	}
	writeJSON(w, 200, emailSyncResponse{Fetched: result.Fetched, Created: result.Created, Duplicates: result.Duplicates})
}
func (s *Server) channels(w http.ResponseWriter, r *http.Request, org string) {
	rows, e := s.q.Query(r.Context(), `SELECT id::text,channel,provider,status,display_name,from_address::text,capabilities,settings,created_at,inbox_status,outbox_status FROM channel_accounts WHERE org_id=$1::uuid ORDER BY created_at`, org)
	if e != nil {
		s.serverError(w, r, e)
		return
	}
	defer rows.Close()
	out := make([]channelResponse, 0)
	for rows.Next() {
		var id, ch, p, st, name, addr, inboxStatus, outboxStatus string
		var caps, settings []byte
		var at time.Time
		if e = rows.Scan(&id, &ch, &p, &st, &name, &addr, &caps, &settings, &at, &inboxStatus, &outboxStatus); e != nil {
			s.serverError(w, r, e)
			return
		}
		if !json.Valid(caps) {
			s.serverError(w, r, errors.New("channel capabilities contain invalid JSON"))
			return
		}
		item := channelResponse{ID: id, Channel: ch, Provider: p, Status: st, Name: name, Address: addr, Capabilities: caps, CreatedAt: at, InboxStatus: inboxStatus, OutboxStatus: outboxStatus}
		if ch == "email" {
			setup, setupErr := email.SetupForUI(p, settings)
			if setupErr != nil {
				s.serverError(w, r, setupErr)
				return
			}
			item.EmailSetup = &setup
		} else {
			if !json.Valid(settings) {
				s.serverError(w, r, errors.New("channel settings contain invalid JSON"))
				return
			}
			item.Settings = settings
		}
		out = append(out, item)
	}
	writeJSON(w, 200, out)
}
func (s *Server) addChannel(w http.ResponseWriter, r *http.Request, org string) {
	if s.box == nil {
		writeError(w, 503, "set APP_ENCRYPTION_KEY before connecting a channel")
		return
	}
	var in struct {
		Channel          string             `json:"channel"`
		Address          string             `json:"address"`
		Name             string             `json:"name"`
		Settings         json.RawMessage    `json:"settings"`
		EmailSetup       email.Setup        `json:"email_setup"`
		EmailCredentials email.SetupSecrets `json:"email_credentials"`
		Credentials      map[string]string  `json:"credentials"`
	}
	if !decodeRequest(w, r, &in, "invalid channel data") {
		return
	}
	part := r.URL.Query().Get("part")
	provider := ""
	var caps json.RawMessage
	var err error
	switch in.Channel {
	case "email":
		adapters := email.RegisteredAdapters()
		if len(adapters) != 1 {
			writeError(w, http.StatusServiceUnavailable, "email requires one configured connection adapter")
			return
		}
		provider = adapters[0]
		if _, e := email.ForProviderWithDeps(provider, s.emailDeps); e != nil {
			writeError(w, 400, e.Error())
			return
		}
		if part == "" {
			part = "both"
		}
		if part != "inbox" && part != "outbox" && part != "both" {
			writeError(w, 400, "part must be inbox or outbox")
			return
		}
		var e error
		in.Settings, e = email.UpdateSetup(provider, nil, in.EmailSetup, part)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		credentialValues, credentialErr := email.SetupCredentials(provider, in.EmailCredentials, part)
		if credentialErr != nil {
			writeError(w, 400, credentialErr.Error())
			return
		}
		in.Credentials = credentialValues.Values
		c, ok := email.CapabilitiesFor(provider)
		if !ok {
			writeError(w, 400, "unknown email provider")
			return
		}
		caps, err = json.Marshal(c)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		normalized, e := email.NormalizeSettings(provider, in.Settings)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		in.Settings = normalized
		keys := make([]string, 0, len(in.Credentials))
		for key := range in.Credentials {
			keys = append(keys, key)
		}
		if e := email.ValidateCredentialKeys(provider, keys); e != nil {
			writeError(w, 400, e.Error())
			return
		}
	case "whatsapp":
		provider = messaging.ProviderWhatsAppCloud
		c, ok := messaging.CapabilitiesFor(provider)
		if !ok {
			writeError(w, http.StatusBadRequest, "unknown WhatsApp provider")
			return
		}
		caps, err = json.Marshal(c)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if len(in.Settings) == 0 {
			in.Settings = json.RawMessage(`{}`)
		}
	default:
		writeError(w, 400, "channel must be email or whatsapp")
		return
	}
	if strings.TrimSpace(in.Address) == "" {
		writeError(w, 400, "address is required")
		return
	}
	if !json.Valid(caps) {
		s.serverError(w, r, errors.New("channel capabilities contain invalid JSON"))
		return
	}
	var id string
	e := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO channel_accounts(org_id,channel,provider,status,display_name,from_address,settings,capabilities) VALUES($1::uuid,$2,$3,'unverified',$4,$5::citext,$6::jsonb,$7::jsonb) RETURNING id::text`, org, in.Channel, provider, in.Name, in.Address, string(in.Settings), string(caps)).Scan(&id); err != nil {
			return err
		}
		for k, v := range in.Credentials {
			if v == "" {
				continue
			}
			sealed, err := s.box.Seal(v)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,$2,$3) ON CONFLICT(account_id,credential_key) DO UPDATE SET secret_ciphertext=excluded.secret_ciphertext`, id, k, sealed); err != nil {
				return err
			}
		}
		return nil
	})
	if e != nil {
		var pgErr *pgconn.PgError
		if errors.As(e, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "this channel address is already linked")
		} else {
			s.serverError(w, r, e)
		}
		return
	}
	writeJSON(w, 201, channelCreatedResponse{ID: id, Status: "unverified"})
}

func (s *Server) updateChannel(w http.ResponseWriter, r *http.Request, org, id string) {
	if s.box == nil {
		writeError(w, 503, "set APP_ENCRYPTION_KEY before connecting a channel")
		return
	}
	var currentChannel, provider string
	var existingSettings []byte
	if err := s.q.QueryRow(r.Context(), `SELECT channel,provider,settings FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid`, id, org).Scan(&currentChannel, &provider, &existingSettings); err != nil {
		s.serverError(w, r, err)
		return
	}
	var in struct {
		Channel          string             `json:"channel"`
		Address          string             `json:"address"`
		Name             string             `json:"name"`
		Settings         json.RawMessage    `json:"settings"`
		EmailSetup       email.Setup        `json:"email_setup"`
		EmailCredentials email.SetupSecrets `json:"email_credentials"`
		Credentials      map[string]string  `json:"credentials"`
	}
	if !decodeRequest(w, r, &in, "invalid channel settings") {
		return
	}
	if in.Channel != "" && in.Channel != currentChannel {
		writeError(w, 400, "channel type cannot be changed")
		return
	}
	part := r.URL.Query().Get("part")
	if currentChannel == "email" && part != "" && part != "inbox" && part != "outbox" {
		writeError(w, http.StatusBadRequest, "part must be inbox or outbox")
		return
	}
	if currentChannel == "email" && part == "" {
		writeError(w, http.StatusBadRequest, "choose the inbox or outbox to update")
		return
	}
	switch currentChannel {
	case "email":
		direction := part
		if direction == "" {
			direction = "both"
		}
		settings, setupErr := email.UpdateSetup(provider, existingSettings, in.EmailSetup, direction)
		if setupErr != nil {
			writeError(w, http.StatusBadRequest, setupErr.Error())
			return
		}
		in.Settings = settings
		credentials, credentialErr := email.SetupCredentials(provider, in.EmailCredentials, direction)
		if credentialErr != nil {
			writeError(w, 400, credentialErr.Error())
			return
		}
		in.Credentials = credentials.Values
		value, err := email.NormalizeSettings(provider, in.Settings)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		in.Settings = value
		keys := make([]string, 0, len(in.Credentials))
		for key := range in.Credentials {
			keys = append(keys, key)
		}
		if err := email.ValidateCredentialKeys(provider, keys); err != nil {
			writeError(w, 400, err.Error())
			return
		}
	case "whatsapp":
		var value struct {
			PhoneNumberID string `json:"phone_number_id"`
			WABA          string `json:"waba_id"`
		}
		if json.Unmarshal(in.Settings, &value) != nil || strings.TrimSpace(value.PhoneNumberID) == "" {
			writeError(w, 400, "WhatsApp phone_number_id is required")
			return
		}
	default:
		writeError(w, 400, "unsupported channel")
		return
	}
	if strings.TrimSpace(in.Address) == "" {
		writeError(w, 400, "address is required")
		return
	}
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var query string
		switch {
		case currentChannel == "email" && part == "outbox":
			query = `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,outbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
		case currentChannel == "email" && part == "inbox":
			query = `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',inbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
		case currentChannel == "email":
			query = `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',inbox_status='not_connected',outbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
		default:
			query = `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
		}
		if _, err := tx.Exec(ctx, query, id, org, in.Name, in.Address, string(in.Settings)); err != nil {
			return err
		}
		for kind, secret := range in.Credentials {
			if strings.TrimSpace(secret) == "" {
				continue
			}
			if currentChannel == "whatsapp" && kind != "whatsapp_access_token" && kind != "whatsapp_webhook_verify_token" {
				return errors.New("unsupported WhatsApp credential type")
			}
			sealed, err := s.box.Seal(secret)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,$2,$3) ON CONFLICT(account_id,credential_key) DO UPDATE SET secret_ciphertext=excluded.secret_ciphertext`, id, kind, sealed); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		writeError(w, 400, "channel settings could not be saved")
		return
	}
	writeJSON(w, 200, channelCreatedResponse{ID: id, Status: "unverified", Provider: provider})
}
func (s *Server) openCredentials(ctx context.Context, account string) (map[string]string, error) {
	rows, e := s.q.Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, account)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if e = rows.Scan(&k, &v); e != nil {
			return nil, e
		}
		v, e = s.box.Open(v)
		if e != nil {
			return nil, e
		}
		m[k] = v
	}
	return m, rows.Err()
}
func (s *Server) whatsAppCredentials(ctx context.Context, id string) (messaging.Credentials, error) {
	m, e := s.openCredentials(ctx, id)
	return messaging.Credentials{AccessToken: m["whatsapp_access_token"], WebhookVerifyToken: m["whatsapp_webhook_verify_token"]}, e
}
func (s *Server) emailCredentials(ctx context.Context, id string) (email.Credentials, error) {
	m, e := s.openCredentials(ctx, id)
	return email.Credentials{Values: m}, e
}
