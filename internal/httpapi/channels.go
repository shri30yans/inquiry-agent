package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

type emailSyncResponse struct {
	Fetched    int `json:"fetched"`
	Created    int `json:"created"`
	Duplicates int `json:"duplicates"`
}

type channelResponse struct {
	ID                   string          `json:"id"`
	Channel              string          `json:"channel"`
	Provider             string          `json:"provider"`
	Status               string          `json:"status"`
	Name                 string          `json:"name"`
	Address              string          `json:"address"`
	Capabilities         json.RawMessage `json:"capabilities"`
	CreatedAt            time.Time       `json:"created_at"`
	InboxStatus          string          `json:"inbox_status"`
	OutboxStatus         string          `json:"outbox_status"`
	HandlingPolicyID     string          `json:"handling_policy_id"`
	HandlingPolicyName   string          `json:"handling_policy_name"`
	HandlingResponseMode string          `json:"handling_response_mode"`
	HandlingAgentID      *string         `json:"handling_agent_id"`
	HandlingAgentName    *string         `json:"handling_agent_name"`
	EmailSetup           *email.Setup    `json:"email_setup,omitempty"`
	Settings             json.RawMessage `json:"settings,omitempty"`
}

func (s *Server) verifyChannel(w http.ResponseWriter, r *http.Request, org, id string) {
	if !s.limitAction(w, r, "channel.verify", 5, time.Minute) {
		return
	}
	part := r.URL.Query().Get("part")
	account, err := s.channelRepo.Get(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, channels.ErrNotFound) {
			writeError(w, http.StatusNotFound, "channel account not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	channel, provider, address, raw := account.Channel, account.Provider, account.Address, account.Settings
	if channel == "website" {
		if _, err := website.NormalizeWebsiteSettings(raw, s.cfg.Mode == config.ModeDevelopment); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, channelVerificationResponse{Status: "active"})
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
		redacted := errors.New(secrets.Redact(detail.Error()))
		if err := s.channelRepo.RecordVerification(r.Context(), org, id, channel, part, redacted); err != nil {
			s.serverError(w, r, err)
			return
		}
		writeError(w, 422, secrets.Redact(detail.Error()))
		return
	}
	if err := s.channelRepo.RecordVerification(r.Context(), org, id, channel, part, nil); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, channelVerificationResponse{Status: "connected", Part: part})
}
func (s *Server) syncEmail(w http.ResponseWriter, r *http.Request, org, id string) {
	if !s.limitAction(w, r, "channel.sync", 3, time.Minute) {
		return
	}
	result, err := s.emailSync.SyncAccount(r.Context(), org, id)
	switch {
	case errors.Is(err, channelsync.ErrSyncInProgress):
		writeError(w, http.StatusConflict, "a sync for this inbox is already running; new mail will appear when it finishes")
		return
	case errors.Is(err, channelsync.ErrAccountNotSyncable):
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
	accounts, err := s.channelRepo.List(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := make([]channelResponse, 0, len(accounts))
	for _, account := range accounts {
		if !json.Valid(account.Capabilities) {
			s.serverError(w, r, errors.New("channel capabilities contain invalid JSON"))
			return
		}
		item := channelResponse{ID: account.ID, Channel: account.Channel, Provider: account.Provider, Status: account.Status, Name: account.Name, Address: account.Address, Capabilities: account.Capabilities, CreatedAt: account.CreatedAt, InboxStatus: account.InboxStatus, OutboxStatus: account.OutboxStatus, HandlingPolicyID: account.HandlingPolicyID, HandlingPolicyName: account.HandlingPolicyName, HandlingResponseMode: account.HandlingResponseMode, HandlingAgentID: account.HandlingAgentID, HandlingAgentName: account.HandlingAgentName}
		if account.Channel == "email" {
			setup, setupErr := email.SetupForUI(account.Provider, account.Settings)
			if setupErr != nil {
				s.serverError(w, r, setupErr)
				return
			}
			item.EmailSetup = &setup
		} else {
			if !json.Valid(account.Settings) {
				s.serverError(w, r, errors.New("channel settings contain invalid JSON"))
				return
			}
			item.Settings = account.Settings
		}
		out = append(out, item)
	}
	writeJSON(w, 200, out)
}
func (s *Server) addChannel(w http.ResponseWriter, r *http.Request, org string) {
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
	if in.Channel != "website" && s.box == nil {
		writeError(w, 503, "set APP_ENCRYPTION_KEY before connecting a channel")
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
		in.Settings, err = normalizeWhatsAppChannelSettings(in.Settings, s.cfg.Mode)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	case "website":
		if len(in.Credentials) != 0 || part != "" {
			writeError(w, http.StatusBadRequest, "website channels use visitor sessions and do not accept provider credentials or connection parts")
			return
		}
		provider = "website_api"
		in.Settings, err = website.NormalizeWebsiteSettings(in.Settings, s.cfg.Mode == config.ModeDevelopment)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		in.Address = "website-" + ids.New()
		caps = json.RawMessage(`{"text":true,"attachments":false}`)
	default:
		writeError(w, 400, "channel must be email, whatsapp, or website")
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
	encryptedCredentials := make(map[string]string, len(in.Credentials))
	for key, secret := range in.Credentials {
		if secret == "" {
			continue
		}
		sealed, err := s.box.Seal(secret)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		encryptedCredentials[key] = sealed
	}
	id, err := s.channelRepo.Create(r.Context(), org, channels.NewAccount{
		Channel: in.Channel, Provider: provider, Name: in.Name, Address: in.Address,
		Settings: in.Settings, Capabilities: caps, Credentials: encryptedCredentials,
	})
	if err != nil {
		if errors.Is(err, channels.ErrDuplicateAddress) {
			writeError(w, http.StatusConflict, "this channel address is already linked")
		} else {
			s.serverError(w, r, err)
		}
		return
	}
	status := "unverified"
	if in.Channel == "website" {
		status = "active"
	}
	writeJSON(w, 201, channelCreatedResponse{ID: id, Status: status, Provider: provider})
}

func (s *Server) updateChannel(w http.ResponseWriter, r *http.Request, org, id string) {
	account, err := s.channelRepo.Get(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, channels.ErrNotFound) {
			writeError(w, http.StatusNotFound, "channel account not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	currentChannel, provider, existingSettings := account.Channel, account.Provider, account.Settings
	if currentChannel != "website" && s.box == nil {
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
		in.Settings, err = normalizeWhatsAppChannelSettings(in.Settings, s.cfg.Mode)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	case "website":
		if len(in.Credentials) != 0 || part != "" {
			writeError(w, http.StatusBadRequest, "website channels do not accept provider credentials or connection parts")
			return
		}
		in.Settings, err = website.NormalizeWebsiteSettings(in.Settings, s.cfg.Mode == config.ModeDevelopment)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		in.Address = account.Address
	default:
		writeError(w, 400, "unsupported channel")
		return
	}
	if strings.TrimSpace(in.Address) == "" {
		writeError(w, 400, "address is required")
		return
	}
	encryptedCredentials := make(map[string]string, len(in.Credentials))
	for key, secret := range in.Credentials {
		if strings.TrimSpace(secret) == "" {
			continue
		}
		if currentChannel == "whatsapp" && key != "whatsapp_access_token" && key != "whatsapp_webhook_verify_token" {
			writeError(w, http.StatusBadRequest, "unsupported WhatsApp credential type")
			return
		}
		sealed, err := s.box.Seal(secret)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		encryptedCredentials[key] = sealed
	}
	err = s.channelRepo.Update(r.Context(), org, id, channels.UpdateAccount{
		Channel: currentChannel, Part: part, Name: in.Name, Address: in.Address,
		Settings: in.Settings, Credentials: encryptedCredentials,
	})
	if err != nil {
		if errors.Is(err, channels.ErrNotFound) {
			writeError(w, http.StatusNotFound, "channel account not found")
			return
		}
		if errors.Is(err, channels.ErrDuplicateAddress) {
			writeError(w, http.StatusConflict, "this channel address is already linked")
			return
		}
		writeError(w, http.StatusBadRequest, "channel settings could not be saved")
		return
	}
	writeJSON(w, 200, channelCreatedResponse{ID: id, Status: "unverified", Provider: provider})
}
func (s *Server) openCredentials(ctx context.Context, account string) (map[string]string, error) {
	ciphertexts, err := s.channelRepo.Credentials(ctx, account)
	if err != nil {
		return nil, err
	}
	credentials := make(map[string]string, len(ciphertexts))
	for key, ciphertext := range ciphertexts {
		value, err := s.box.Open(ciphertext)
		if err != nil {
			return nil, err
		}
		credentials[key] = value
	}
	return credentials, nil
}
func (s *Server) whatsAppCredentials(ctx context.Context, id string) (messaging.Credentials, error) {
	m, e := s.openCredentials(ctx, id)
	return messaging.Credentials{AccessToken: m["whatsapp_access_token"], WebhookVerifyToken: m["whatsapp_webhook_verify_token"]}, e
}
func (s *Server) emailCredentials(ctx context.Context, id string) (email.Credentials, error) {
	m, e := s.openCredentials(ctx, id)
	return email.Credentials{Values: m}, e
}
