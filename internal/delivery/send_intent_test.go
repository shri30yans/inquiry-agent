package delivery

import "testing"

func TestHashReplyIntentNormalizesMailboxAndAttachmentSets(t *testing.T) {
	base := ReplyReservation{
		OrganizationID: "org", ConversationID: "conversation", AccountID: "account",
		Channel: "email", SourceMessageID: "source", Subject: "Question", Body: "Answer",
		AttachmentIDs: []string{"B", "a", "a"},
		Envelope: ReplyEnvelope{
			FromAddress: "Support@Example.COM", FromName: " Support ",
			To:         []ReplyMailbox{{Address: "Customer@Example.COM", DisplayName: "Customer"}},
			References: []string{" <first@example.test> "},
		},
	}
	replay := base
	replay.AttachmentIDs = []string{"a", "b"}
	replay.Envelope = ReplyEnvelope{
		FromAddress: " support@example.com ", FromName: "Support",
		To:         []ReplyMailbox{{Address: "customer@example.com", DisplayName: "Customer"}},
		References: []string{"<first@example.test>"},
	}

	first, err := hashReplyIntent(base)
	if err != nil {
		t.Fatalf("hash first intent: %v", err)
	}
	second, err := hashReplyIntent(replay)
	if err != nil {
		t.Fatalf("hash normalized replay: %v", err)
	}
	if first != second {
		t.Fatal("equivalent mailbox casing and attachment sets produced different intent hashes")
	}
}

func TestHashReplyIntentNormalizesWhatsAppPhoneAddresses(t *testing.T) {
	formatted := ReplyReservation{
		OrganizationID: "org", ConversationID: "conversation", AccountID: "account",
		Channel: "whatsapp", SourceMessageID: "source", Body: "Answer",
		Envelope: ReplyEnvelope{FromAddress: "+1 (555) 000-1111", To: []ReplyMailbox{{Address: "+1 (555) 000-2222"}}},
	}
	canonical := formatted
	canonical.Envelope = ReplyEnvelope{FromAddress: "+15550001111", To: []ReplyMailbox{{Address: "+15550002222"}}}

	first, err := hashReplyIntent(formatted)
	if err != nil {
		t.Fatalf("hash formatted phone intent: %v", err)
	}
	second, err := hashReplyIntent(canonical)
	if err != nil {
		t.Fatalf("hash canonical phone intent: %v", err)
	}
	if first != second {
		t.Fatal("equivalent WhatsApp phone formatting produced different intent hashes")
	}
}
