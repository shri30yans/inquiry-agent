package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// ContactIdentifier is how an inbound sender is recognised as a contact. Values
// are normalised exactly as the contacts API normalises manual entries, so a
// contact added by hand is matched by their first message.
type ContactIdentifier struct {
	Kind        string
	Value       string
	Raw         string
	Channel     string
	DisplayName string
	// providerVerified is true when the channel provider vouches for the
	// identity (WhatsApp numbers). An email From header can be forged, so it
	// is recorded as inferred by the system.
	ProviderVerified bool
}

// linkConversationContact finds the contact that owns the sender's identity in
// the workspace, creates one when the sender is new, and links the
// conversation to it if the conversation has no contact yet. It runs inside
// the ingest transaction so a message is never stored without its link.
func linkContact(ctx context.Context, tx db.Querier, orgID, conversationID string, sender ContactIdentifier) error {
	// Two first messages from the same new sender must not create two contacts.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2 || ':' || $3, 0))`, orgID, sender.Kind, sender.Value); err != nil {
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

// LinkContact ensures a provider identity is linked to the conversation.
func LinkContact(ctx context.Context, tx db.Querier, orgID, conversationID string, sender ContactIdentifier) error {
	return linkContact(ctx, tx, orgID, conversationID, sender)
}

// findContact resolves an identity to its active contact, following a merge
// to the surviving contact, and records that the identity was seen.
func findContact(ctx context.Context, tx db.Querier, orgID string, sender ContactIdentifier) (string, error) {
	var customerID string
	err := tx.QueryRow(ctx, `
		UPDATE customer_identities i SET last_seen_at = now()
		FROM customers c
		WHERE i.org_id = $1::uuid AND i.kind = $2 AND i.value = $3
		  AND c.id = i.customer_id AND c.org_id = i.org_id
		RETURNING COALESCE(c.merged_into, c.id)::text`, orgID, sender.Kind, sender.Value).Scan(&customerID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("find contact by identity: %w", err)
	}
	return customerID, err
}

func createContact(ctx context.Context, tx db.Querier, orgID string, sender ContactIdentifier) (string, error) {
	name := sender.DisplayName
	if name == "" {
		name = sender.Value
	}
	var customerID string
	if err := tx.QueryRow(ctx, `INSERT INTO customers (org_id, display_name, source_channel) VALUES ($1::uuid, $2, $3) RETURNING id::text`,
		orgID, truncateRunes(name, 160), sender.Channel).Scan(&customerID); err != nil {
		return "", fmt.Errorf("create contact: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO customer_identities (org_id, customer_id, kind, value, raw_value, channel, verified_by, verified_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6,
		        CASE WHEN $7 THEN 'provider' ELSE 'system' END, CASE WHEN $7 THEN now() END)`,
		orgID, customerID, sender.Kind, sender.Value, sender.Raw, sender.Channel, sender.ProviderVerified); err != nil {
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
