//go:build integration

package httpapi

import (
	"net/http"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/analytics"
)

func TestIntegrationAnalyticsEndpointIncludesPilotMeasures(t *testing.T) {
	fx := newReplyFixture(t)
	var report analytics.Report
	if status := fx.client.do(http.MethodGet, "/api/analytics?org="+fx.org+"&days=30", nil, &report); status != http.StatusOK {
		t.Fatalf("analytics status = %d", status)
	}
	if report.PeriodDays != 30 || report.Conversations.InboundMessages == 0 {
		t.Fatalf("analytics response lost its selected period or existing fields: %+v", report)
	}
	if report.HandledBy.NoReply != 2 || report.Handoffs.Count != 0 || report.KnowledgeGaps.Open != 0 || report.Outbound.Confirmed != 0 || report.ContactCapture.Shown != 0 || report.FollowUp.Completed != 0 {
		t.Fatalf("analytics response omitted the pilot measure groups: %+v", report)
	}
	if len(report.ChannelHealth) != 1 || report.ChannelHealth[0].Channel != "whatsapp" {
		t.Fatalf("analytics channel health = %+v", report.ChannelHealth)
	}
}
