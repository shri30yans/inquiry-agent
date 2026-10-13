package inbox

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// senderIdentity is how an inbound sender is recognised as a contact. Values
// are normalised exactly as the contacts API normalises manual entries, so a
// contact added by hand is matched by their first message.
type senderIdentity struct {
	kind        string // "email" or "phone", matching customer_identities.kind
	value       string
	raw         string
	channel     string // "email" or "whatsapp"
	displayName string
	// providerVerified is true when the channel provider vouches for the
	// identity (WhatsApp numbers). An email From header can be forged, so it
	// is recorded as inferred by the system.
	providerVerified bool
}

// emailSender returns the identity for an email From address, or false when
// the address is unusable.
func emailSender(address, displayName string) (senderIdentity, bool) {
	parsed, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil || parsed.Address == "" {
		return senderIdentity{}, false
	}
	return senderIdentity{
		kind: "email", value: strings.ToLower(parsed.Address), raw: address, channel: "email",
		displayName: strings.TrimSpace(displayName),
	}, true
}

// whatsappSender returns the identity for a WhatsApp sender's number, or false
// when the number cannot be normalised.
func whatsappSender(contact messaging.Contact) (senderIdentity, bool) {
	raw := contact.Address
	if raw == "" {
		raw = contact.ProviderID
	}
	number := messaging.NormalizeNumberIdentity(raw)
	if number == "" {
		return senderIdentity{}, false
	}
	return senderIdentity{
		kind: "phone", value: number, raw: raw, channel: "whatsapp",
		displayName: strings.TrimSpace(contact.DisplayName), providerVerified: true,
	}, true
}

// linkConversationContact finds the contact that owns the sender's identity in
// the workspace, creates one when the sender is new, and links the
// conversation to it if the conversation has no contact yet. It runs inside
// the ingest transaction so a message is never stored without its link.
func linkConversationContact(ctx context.Context, tx db.Querier, orgID, conversationID string, sender senderIdentity) error {
	// Two first messages from the same new sender must not create two contacts.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2 || ':' || $3, 0))`, orgID, sender.kind, sender.value); err != nil {
		return fmt.Errorf("lock sender identity: %w", err)
	}
	customerID, err := findContact(ctx, tx, orgID, sender)
	if errors.Is(err, pgx.ErrNoRows) {
		customerID, err = createContact(ctx, tx, orgID, sender)
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE conversations SET customer_id = $3::uuid WHERE id = $1::uuid AND org_id = $2::uuid AND customer_id IS NULL`, conversationID, orgID, customerID); err != nil {
		return fmt.Errorf("link conversation to contact: %w", err)
	}
	return nil
}

// findContact resolves an identity to its active contact, following a merge
// to the surviving contact, and records that the identity was seen.
func findContact(ctx context.Context, tx db.Querier, orgID string, sender senderIdentity) (string, error) {
	var customerID string
	err := tx.QueryRow(ctx, `
		UPDATE customer_identities i SET last_seen_at = now()
		FROM customers c
		WHERE i.org_id = $1::uuid AND i.kind = $2 AND i.value = $3
		  AND c.id = i.customer_id AND c.org_id = i.org_id
		RETURNING COALESCE(c.merged_into, c.id)::text`, orgID, sender.kind, sender.value).Scan(&customerID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("find contact by identity: %w", err)
	}
	return customerID, err
}

func createContact(ctx context.Context, tx db.Querier, orgID string, sender senderIdentity) (string, error) {
	name := sender.displayName
	if name == "" {
		name = sender.value
	}
	var customerID string
	if err := tx.QueryRow(ctx, `INSERT INTO customers (org_id, display_name, source_channel) VALUES ($1::uuid, $2, $3) RETURNING id::text`,
		orgID, truncateRunes(name, 160), sender.channel).Scan(&customerID); err != nil {
		return "", fmt.Errorf("create contact: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO customer_identities (org_id, customer_id, kind, value, raw_value, channel, verified_by, verified_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6,
		        CASE WHEN $7 THEN 'provider' ELSE 'system' END, CASE WHEN $7 THEN now() END)`,
		orgID, customerID, sender.kind, sender.value, sender.raw, sender.channel, sender.providerVerified); err != nil {
		return "", fmt.Errorf("record contact identity: %w", err)
	}
	return customerID, nil
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
