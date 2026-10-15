//go:build integration

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationWhatsAppTemplateUpdateIsValidatedAndWorkspaceScoped(t *testing.T) {
	f := dbtest.New(t)
	server := newIntegrationServer(t, f.DB, config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}})
	api := httptest.NewServer(server.Handler())
	t.Cleanup(api.Close)
	client := newClient(t, api.URL)
	owner := createWorkspace(t, client, uniqueEmail(t, "wa-template-owner"), "Owner", unique(t, "WhatsApp templates"))
	orgID := owner.Workspaces[0].ID
	accountID := ids.New()
	f.Exec(t, context.Background(), `INSERT INTO channel_accounts(id,org_id,channel,provider,status,display_name,from_address,settings) VALUES($1::uuid,$2::uuid,'whatsapp','whatsapp_cloud','active','Sales','+14155552671',jsonb_build_object('phone_number_id',$3::text))`, accountID, orgID, fmt.Sprint(time.Now().UnixNano()))

	path := "/api/templates?org=" + orgID
	var first, second idResponse
	if status := client.do(http.MethodPost, path, map[string]any{"account_id": accountID, "label": "Order update", "provider_template_name": "order_update", "language": "en_US", "body_parameter_count": 1}, &first); status != http.StatusCreated {
		t.Fatalf("create first template status=%d", status)
	}
	if status := client.do(http.MethodPost, path, map[string]any{"account_id": accountID, "label": "Billing", "provider_template_name": "billing_update", "language": "en_US", "body_parameter_count": 0}, &second); status != http.StatusCreated {
		t.Fatalf("create second template status=%d", status)
	}
	if first.ID == second.ID || first.ID == "" || second.ID == "" {
		t.Fatalf("template IDs are not unique: first=%q second=%q", first.ID, second.ID)
	}
	templatePath := "/api/templates/" + first.ID + "?org=" + orgID
	updated := map[string]any{"account_id": accountID, "label": "Order status", "provider_template_name": "order_status", "language": "en_US", "body_parameter_count": 2}
	if status := client.do(http.MethodPut, templatePath, updated, nil); status != http.StatusOK {
		t.Fatalf("update template status=%d", status)
	}
	if status := client.do(http.MethodPut, templatePath, map[string]any{"account_id": accountID, "label": "Order status", "provider_template_name": "billing_update", "language": "en_US", "body_parameter_count": 2}, nil); status != http.StatusConflict {
		t.Fatalf("duplicate approved template update status=%d, want %d", status, http.StatusConflict)
	}
	if status := client.do(http.MethodPut, templatePath, map[string]any{"account_id": accountID, "label": "", "provider_template_name": "bad name", "language": "en-us", "body_parameter_count": 22}, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid template update status=%d, want %d", status, http.StatusBadRequest)
	}

	var templates []savedTemplate
	if status := client.do(http.MethodGet, path, nil, &templates); status != http.StatusOK || len(templates) != 2 {
		t.Fatalf("list templates status=%d templates=%+v", status, templates)
	}
	var saved *savedTemplate
	for i := range templates {
		if templates[i].ID == first.ID {
			saved = &templates[i]
		}
	}
	if saved == nil || saved.Label != "Order status" || saved.ProviderTemplateName != "order_status" || saved.BodyParameterCount != 2 {
		t.Fatalf("saved template after update=%+v", saved)
	}
	if status := client.do(http.MethodPut, "/api/templates/"+ids.New()+"?org="+orgID, updated, nil); status != http.StatusNotFound {
		t.Fatalf("missing template update status=%d, want %d", status, http.StatusNotFound)
	}

	otherClient := newClient(t, api.URL)
	other := createWorkspace(t, otherClient, uniqueEmail(t, "wa-template-other"), "Other owner", unique(t, "Other WhatsApp workspace"))
	if status := otherClient.do(http.MethodPut, "/api/templates/"+first.ID+"?org="+other.Workspaces[0].ID, updated, nil); status != http.StatusNotFound {
		t.Fatalf("cross-workspace template update status=%d, want %d", status, http.StatusNotFound)
	}
}
