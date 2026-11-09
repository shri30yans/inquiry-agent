//go:build integration

package scenarios

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
)

type scenarioWebhook struct {
	calls int
	keys  []string
}

func (w *scenarioWebhook) Do(req *http.Request) (*http.Response, error) {
	w.calls++
	w.keys = append(w.keys, req.Header.Get("Idempotency-Key"))
	status := http.StatusServiceUnavailable
	if w.calls > 1 {
		status = http.StatusNoContent
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

func TestIntegrationFailedCRMExportIsRecordedAndBoundedlyRetried(t *testing.T) {
	f := newScenario(t)
	webhook := &scenarioWebhook{}
	outboundRepo, ok := f.api.Outbound.(interface{ SetHTTPDoer(outbound.HTTPDoer) })
	if !ok {
		t.Fatal("application outbound implementation cannot configure scenario transport")
	}
	outboundRepo.SetHTTPDoer(webhook)
	var configured struct {
		Secret string `json:"signing_secret"`
	}
	if code := f.adminCall(t, http.MethodPut, "/api/outbound/webhook", map[string]string{"url": "https://example.com/inquiry-events"}, &configured); code != http.StatusCreated || configured.Secret == "" {
		t.Fatalf("configure outbound webhook: status=%d secret_present=%t", code, configured.Secret != "")
	}
	ctx := context.Background()
	leadID, err := f.api.LeadService.Create(ctx, f.org, f.actor, leads.CreateInput{Title: "Scenario export lead", Stage: "new"})
	if err != nil {
		t.Fatalf("create scenario lead: %v", err)
	}
	qualified := "qualified"
	if err := f.api.LeadService.Update(ctx, f.org, leadID, f.actor, leads.UpdateInput{Stage: &qualified}); err != nil {
		t.Fatalf("qualify scenario lead: %v", err)
	}
	worker, ok := f.api.Outbound.(interface {
		DeliverDue(context.Context, int) error
	})
	if !ok {
		t.Fatal("application outbound implementation cannot execute due events")
	}
	var deliveries struct {
		Items []outbound.Delivery `json:"items"`
	}
	if code := f.adminCall(t, http.MethodGet, "/api/outbound/deliveries", nil, &deliveries); code != http.StatusOK || len(deliveries.Items) != 1 {
		t.Fatalf("list requested export: status=%d count=%d", code, len(deliveries.Items))
	}
	eventID := deliveries.Items[0].ID
	if deliveries.Items[0].State != "requested" {
		t.Fatalf("qualified lead export started in state %q", deliveries.Items[0].State)
	}
	if err := worker.DeliverDue(ctx, 10); err == nil {
		t.Fatal("failed webhook attempt was reported as successful")
	}
	if code := f.adminCall(t, http.MethodGet, "/api/outbound/deliveries", nil, &deliveries); code != http.StatusOK || len(deliveries.Items) != 1 {
		t.Fatalf("list failed export: status=%d count=%d", code, len(deliveries.Items))
	}
	failed := deliveries.Items[0]
	if failed.ID != eventID || failed.State != "failed" || failed.AttemptCount != 1 || failed.StatusCode == nil || *failed.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed attempt receipt = %+v", failed)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := worker.DeliverDue(ctx, 10); err != nil {
		t.Fatalf("retry webhook: %v", err)
	}
	deliveries = struct {
		Items []outbound.Delivery `json:"items"`
	}{}
	if code := f.adminCall(t, http.MethodGet, "/api/outbound/deliveries", nil, &deliveries); code != http.StatusOK || len(deliveries.Items) != 1 {
		t.Fatalf("list confirmed export: status=%d count=%d", code, len(deliveries.Items))
	}
	confirmed := deliveries.Items[0]
	if confirmed.State != "confirmed" || confirmed.AttemptCount != 2 || confirmed.StatusCode == nil || *confirmed.StatusCode != http.StatusNoContent {
		t.Fatalf("confirmed attempt receipt = %+v", confirmed)
	}
	if len(webhook.keys) != 2 || webhook.keys[0] != eventID || webhook.keys[1] != eventID {
		t.Fatalf("retry idempotency keys = %v, want stable event id %s", webhook.keys, eventID)
	}
}
