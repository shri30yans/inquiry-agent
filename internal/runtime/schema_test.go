package runtime

import "testing"

func TestReplySchemaRejectsWhatParsingAloneWouldAccept(t *testing.T) {
	valid := `{"reply_intent":"answer","segments":[{"kind":"fact","text":"We open at nine.","entry_id":"e","quote":"We open at 9."}],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`
	if err := ConformsToSchema(ReplySchema, []byte(valid)); err != nil {
		t.Fatalf("a valid reply was rejected: %v", err)
	}
	for name, doc := range map[string]string{
		"empty segment text":    `{"reply_intent":"answer","segments":[{"kind":"fact","text":"","entry_id":"e","quote":"q"}],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`,
		"unknown kind":          `{"reply_intent":"answer","segments":[{"kind":"shout","text":"HI","entry_id":"","quote":""}],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`,
		"unknown intent":        `{"reply_intent":"send_anyway","segments":[],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`,
		"missing field":         `{"reply_intent":"answer","segments":[],"category":"c","confidence":1,"rationale":"r"}`,
		"extra field":           `{"reply_intent":"answer","segments":[],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[],"extra":1}`,
		"segment missing quote": `{"reply_intent":"answer","segments":[{"kind":"fact","text":"t","entry_id":"e"}],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`,
		"not json":              `Sure, we open at nine.`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := ConformsToSchema(ReplySchema, []byte(doc)); err == nil {
				t.Fatal("an invalid reply was accepted")
			}
		})
	}
}
