//go:build integration

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
)

func TestIntegrationAssistantSettingsUseChannelModes(t *testing.T) {
	f := dbtest.New(t)
	cfg := config.Config{
		Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test",
		Files: config.Files{Root: t.TempDir()},
		LLM:   config.LLM{APIKey: "test-key"},
	}
	server := newIntegrationServer(t, f.DB, cfg)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	session := createWorkspace(t, client, uniqueEmail(t, "assistant-owner"), "Owner", unique(t, "Assistant"))
	org := session.Workspaces[0].ID
	path := "/api/assistant?org=" + org

	var settings assistantSettingsResponse
	if status := client.do(http.MethodGet, path, nil, &settings); status != http.StatusOK {
		t.Fatalf("get initial settings status = %d, want 200", status)
	}
	if settings.EmailReplyMode != "off" || settings.WhatsAppReplyMode != "off" || !settings.Configured || settings.CanManage == nil || !*settings.CanManage {
		t.Fatalf("initial assistant settings = %+v, want channel modes off and owner manage access", settings)
	}

	input := map[string]string{
		"email_instructions":       "Email tone",
		"whatsapp_instructions":    "WhatsApp tone",
		"email_reply_mode":         "draft_only",
		"whatsapp_reply_mode":      "safe_auto",
		"email_handoff_message":    "Our email team will follow up.",
		"whatsapp_handoff_message": "Our WhatsApp team will follow up.",
	}
	if status := client.do(http.MethodPost, path, input, &settings); status != http.StatusOK {
		t.Fatalf("save settings status = %d, want 200", status)
	}
	if settings.EmailInstructions != input["email_instructions"] || settings.WhatsAppInstructions != input["whatsapp_instructions"] ||
		settings.EmailReplyMode != "draft_only" || settings.WhatsAppReplyMode != "safe_auto" ||
		settings.EmailHandoffMessage != input["email_handoff_message"] || settings.WhatsAppHandoffMessage != input["whatsapp_handoff_message"] {
		t.Fatalf("saved settings = %+v, want submitted per-channel values", settings)
	}

	if status := client.do(http.MethodGet, path, nil, &settings); status != http.StatusOK {
		t.Fatalf("read saved settings status = %d, want 200", status)
	}
	if settings.EmailReplyMode != "draft_only" || settings.WhatsAppReplyMode != "safe_auto" || settings.WhatsAppInstructions != input["whatsapp_instructions"] {
		t.Fatalf("persisted assistant settings = %+v, want saved per-channel values", settings)
	}

	input["website_reply_mode"] = "draft_only"
	input["website_instructions"] = "Ask the visitor for their part number"
	input["website_handoff_message"] = "Our website team will follow up."
	if status := client.do(http.MethodPost, path, input, &settings); status != 200 || settings.WebsiteReplyMode != "draft_only" {
		t.Fatalf("website policy save: %d %+v", status, settings)
	}
	delete(input, "website_reply_mode")
	delete(input, "website_instructions")
	delete(input, "website_handoff_message")
	if status := client.do(http.MethodPost, path, input, &settings); status != 200 || settings.WebsiteReplyMode != "draft_only" || settings.WebsiteInstructions != "Ask the visitor for their part number" {
		t.Fatalf("old client overwrote website policy: %d %+v", status, settings)
	}

	input["email_reply_mode"] = "always_send"
	if status := client.do(http.MethodPost, path, input, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid reply mode status = %d, want 400", status)
	}
}

func TestIntegrationAssistantCannotEnableWithoutModelConfiguration(t *testing.T) {
	f := dbtest.New(t)
	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}}
	server := newIntegrationServer(t, f.DB, cfg)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	client := newClient(t, ts.URL)
	session := createWorkspace(t, client, uniqueEmail(t, "assistant-owner"), "Owner", unique(t, "Assistant"))
	input := map[string]string{
		"email_instructions":       "",
		"whatsapp_instructions":    "",
		"email_reply_mode":         "off",
		"whatsapp_reply_mode":      "draft_only",
		"email_handoff_message":    "We will follow up.",
		"whatsapp_handoff_message": "We will follow up.",
	}
	if status := client.do(http.MethodPost, "/api/assistant?org="+session.Workspaces[0].ID, input, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("enable without model configuration status = %d, want 503", status)
	}
}
