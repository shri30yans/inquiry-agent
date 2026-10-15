package workflows

import "testing"

func TestWebsiteWorkflowChannelIsolation(t *testing.T) {
	definition, err := NormalizeAndValidate(Definition{
		Trigger:    Trigger{Channels: []string{"website"}},
		Conditions: []Condition{{Field: "message_body", Op: "contains", Value: "quote"}},
		Actions:    []Action{{Type: "escalate_conversation", Reason: "Quote requires review"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"website", "email", "whatsapp"} {
		result := Evaluate(definition, Input{Channel: channel, Body: "Please quote these parts"})
		if result.ShouldRun != (channel == "website") {
			t.Fatalf("channel %s: %+v", channel, result)
		}
	}
}
