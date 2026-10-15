package imapsmtp

import (
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"strings"
	"testing"
)

func TestReservedMessageIDSurvivesSubmissionAndUnknownOutcome(t *testing.T) {
	for _, outcomes := range [][]submissionOutcome{accepted(), {{Stage: stageBodyTransferred, Detail: "connection lost"}}} {
		msg := basicMessage()
		msg.InternetMessageID = "reserved-before-network@example.test"
		conn := &scriptedConn{outcomes: outcomes}
		result, reqs, _ := sendOne(t, conn, msg, email.Deps{})
		if result.ProviderMessageID != "<"+msg.InternetMessageID+">" {
			t.Fatalf("reserved ID replaced: %q", result.ProviderMessageID)
		}
		if len(reqs) != 1 || !strings.Contains(strings.ToLower(string(reqs[0].Body)), "message-id: <"+msg.InternetMessageID+">") {
			t.Fatalf("reserved ID absent from MIME")
		}
	}
}
func TestReservedMessageIDRejectsHeaderInjection(t *testing.T) {
	msg := basicMessage()
	msg.InternetMessageID = "reserved@example.test\r\nBcc: victim@example.test"
	conn := &scriptedConn{}
	_, reqs, err := sendOne(t, conn, msg, email.Deps{})
	if err == nil || len(reqs) != 0 {
		t.Fatalf("unsafe identity submitted: error=%v requests=%d", err, len(reqs))
	}
}
