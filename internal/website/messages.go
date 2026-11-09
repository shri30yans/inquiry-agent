package website

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// PostMessage records a bounded visitor message using the normal inbound
// lifecycle. Retries with the same session and request UUID return the original
// message only when the body hash matches.
func (s *WebsiteService) PostMessage(ctx context.Context, token, origin, clientRequestID, body string) (WebsiteMessage, bool, error) {
	if err := ids.Validate(clientRequestID); err != nil || !validWebsiteBody(body) {
		return WebsiteMessage{}, false, ErrWebsiteInvalidMessage
	}
	body = strings.TrimSpace(body)
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteMessage{}, false, ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return WebsiteMessage{}, false, ErrWebsiteSessionInvalid
	}
	payloadHash := sha256.Sum256([]byte(body))
	var message WebsiteMessage
	replayed := false
	err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return err
		}
		if scope.VisitorID != "" {
			if err := (emailRepository{}).UpdateVisitorLastSeen(ctx, tx, scope.VisitorID, s.clk.Now().UTC()); err != nil {
				return fmt.Errorf("website: record visitor message activity: %w", err)
			}
		}
		if err := enforceBeforeChat(ctx, tx, scope); err != nil {
			return err
		}
		replayRecord, err := (messagesRepository{}).FindReplay(ctx, tx, scope.VisitorID, clientRequestID)
		if err == nil {
			if len(replayRecord.PayloadHash) != len(payloadHash) || !equalBytes(replayRecord.PayloadHash, payloadHash[:]) {
				return ErrWebsiteMessageConflict
			}
			message, err = (messagesRepository{}).LoadMessage(ctx, tx, replayRecord.MessageID, scope)
			if err != nil {
				return fmt.Errorf("website: read replayed website message: %w", err)
			}
			replayed = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("website: check website request replay: %w", err)
		}
		accountAddress, err := (messagesRepository{}).AccountAddress(ctx, tx, scope)
		if err != nil {
			return err
		}
		if err := (messagesRepository{}).LockConversation(ctx, tx, scope); err != nil {
			return ErrWebsiteSessionInvalid
		}
		now := s.clk.Now().UTC()
		visitorAddress := "visitor:" + scope.SessionID
		headers, _ := json.Marshal(map[string]string{"website_session_id": scope.SessionID})
		result, err := s.ingest.Ingest(ctx, tx, conversations.IngestInput{OrganizationID: scope.OrganizationID, AccountID: scope.AccountID, Channel: "website", ConversationID: scope.ConversationID, FromAddress: visitorAddress, FromName: "Website visitor", To: []string{accountAddress}, Body: body, Headers: headers, ReceivedAt: now})
		if err != nil {
			return err
		}
		message.ID = result.MessageID
		if err := (messagesRepository{}).RecordRequest(ctx, tx, scope, clientRequestID, payloadHash[:], message.ID); err != nil {
			return fmt.Errorf("website: record website request idempotency: %w", err)
		}
		message.Direction, message.Kind, message.Body, message.State, message.CreatedAt = "inbound", "message", body, "received", now
		return nil
	})
	if err != nil {
		return WebsiteMessage{}, false, err
	}
	return message, replayed, nil
}

func validWebsiteBody(body string) bool {
	if !utf8.ValidString(body) || strings.ContainsRune(body, '\x00') || strings.TrimSpace(body) == "" || len(body) > WebsiteMaxMessageBytes {
		return false
	}
	return utf8.RuneCountInString(body) <= websiteMessageMaxRunes
}

// ListMessages returns visitor-visible messages in chronological order. It
// excludes queued, uncertain, failed, bounced, draft, and internal records.
func (s *WebsiteService) ListMessages(ctx context.Context, token, origin, before string, limit int) (WebsiteMessagePage, error) {
	if limit <= 0 {
		limit = websiteDefaultPageSize
	}
	if limit > websiteMaxPageSize {
		limit = websiteMaxPageSize
	}
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteMessagePage{}, ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return WebsiteMessagePage{}, ErrWebsiteSessionInvalid
	}
	var page WebsiteMessagePage
	page.Messages = []WebsiteMessage{}
	err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return err
		}
		if err := s.ensureContactRequest(ctx, tx, scope); err != nil {
			return err
		}
		captureState := "not_requested"
		if scope.VisitorID != "" {
			captureState, err = (messagesRepository{}).ContactCaptureStatus(ctx, tx, scope.VisitorID)
			if err != nil {
				return fmt.Errorf("website: read contact capture state: %w", err)
			}
			if err := (emailRepository{}).UpdateVisitorLastSeen(ctx, tx, scope.VisitorID, s.clk.Now().UTC()); err != nil {
				return fmt.Errorf("website: record active widget session: %w", err)
			}
		}
		page.HasVerifiedEmail, page.EmailOptedIn, err = (messagesRepository{}).VisitorEmailState(ctx, tx, scope)
		if err != nil {
			return fmt.Errorf("website: read visitor email state: %w", err)
		}
		var beforeAt *time.Time
		var beforeID *string
		if before != "" {
			at, id, err := decodeWebsiteCursor(before)
			if err != nil {
				return ErrWebsiteInvalidCursor
			}
			beforeAt, beforeID = &at, &id
		}
		records, err := (messagesRepository{}).ListVisibleMessages(ctx, tx, websiteMessagePageInput{Scope: scope, BeforeAt: beforeAt, BeforeID: beforeID, Limit: limit + 1})
		if err != nil {
			return fmt.Errorf("website: list website messages: %w", err)
		}
		var all []WebsiteMessage
		for _, record := range records {
			item := record.Message
			if item.Kind == "contact_request" {
				var request ContactRequest
				if err := json.Unmarshal(record.Headers, &request); err != nil {
					return fmt.Errorf("website: decode contact request message: %w", err)
				}
				request.State = captureState
				item.ContactRequest = &request
			}
			all = append(all, item)
		}
		hasMore := len(all) > limit
		if hasMore {
			all = all[:limit]
		}
		for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
			all[i], all[j] = all[j], all[i]
		}
		page.Messages = make([]WebsiteMessage, len(all))
		copy(page.Messages, all)
		if hasMore && len(all) > 0 {
			page.NextCursor = encodeWebsiteCursor(all[0].CreatedAt, all[0].ID)
		}
		return nil
	})
	return page, err
}

func encodeWebsiteCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "\n" + id))
}

func decodeWebsiteCursor(cursor string) (time.Time, string, error) {
	if len(cursor) > 256 {
		return time.Time{}, "", ErrWebsiteInvalidCursor
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.Split(string(decoded), "\n")
	if len(parts) != 2 {
		return time.Time{}, "", ErrWebsiteInvalidCursor
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil || ids.Validate(parts[1]) != nil {
		return time.Time{}, "", ErrWebsiteInvalidCursor
	}
	return at.UTC(), parts[1], nil
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
