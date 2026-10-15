package inbox

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const (
	websiteProvider          = "website_api"
	websiteSessionLifetime   = 24 * time.Hour
	websiteMaxActiveSessions = 10_000
	WebsiteMaxMessageBytes   = 16 * 1024
	websiteMessageMaxRunes   = 20_000
	websiteDefaultPageSize   = 50
	websiteMaxPageSize       = 100
)

var (
	ErrWebsiteSessionInvalid  = errors.New("inbox: website session is invalid or expired")
	ErrWebsiteOriginDenied    = errors.New("inbox: website origin is not allowed")
	ErrWebsiteMessageConflict = errors.New("inbox: website request id is already bound to a different message")
	ErrWebsiteInvalidMessage  = errors.New("inbox: website message is invalid")
	ErrWebsiteInvalidCursor   = errors.New("inbox: website message cursor is invalid")
	ErrWebsiteSessionLimit    = errors.New("inbox: website channel has reached its active visitor session limit")
)

type WebsiteSettings struct {
	AllowedOrigins []string `json:"allowed_origins"`
}

// NormalizeWebsiteSettings validates and canonicalizes the public website
// origins configured for a channel. Local HTTP is only enabled by an explicit
// development-mode caller.
func NormalizeWebsiteSettings(raw []byte, allowLocalHTTP bool) ([]byte, error) {
	var settings WebsiteSettings
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return nil, fmt.Errorf("inbox: decode website settings: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("inbox: website settings must contain exactly one JSON object")
	}
	if len(settings.AllowedOrigins) < 1 || len(settings.AllowedOrigins) > 20 {
		return nil, errors.New("inbox: website channel needs between 1 and 20 allowed origins")
	}
	seen := make(map[string]struct{}, len(settings.AllowedOrigins))
	origins := make([]string, 0, len(settings.AllowedOrigins))
	for _, configured := range settings.AllowedOrigins {
		origin, err := normalizeWebsiteOrigin(configured, allowLocalHTTP)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[origin]; ok {
			return nil, errors.New("inbox: website allowed origins must be unique")
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	sort.Strings(origins)
	settings.AllowedOrigins = origins
	encoded, err := json.Marshal(settings)
	if err != nil {
		return nil, fmt.Errorf("inbox: encode website settings: %w", err)
	}
	return encoded, nil
}

func normalizeWebsiteOrigin(raw string, allowLocalHTTP bool) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "*\\\x00") || strings.EqualFold(raw, "null") {
		return "", errors.New("inbox: website origin must be an exact HTTP(S) origin")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Path != "" || parsed.RawPath != "" || parsed.Host == "" {
		return "", errors.New("inbox: website origin must not include credentials, path, query, or fragment")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(scheme == "http" && allowLocalHTTP && isLocalWebsiteHost(parsed.Hostname())) {
		return "", errors.New("inbox: website origins must use HTTPS (HTTP is limited to local development)")
	}
	host := parsed.Hostname()
	if host == "" || strings.Contains(host, "*") || host != strings.ToLower(host) {
		return "", errors.New("inbox: website origin has an invalid host")
	}
	if port := parsed.Port(); port != "" {
		for _, r := range port {
			if r < '0' || r > '9' {
				return "", errors.New("inbox: website origin has an invalid port")
			}
		}
	}
	canonical := scheme + "://" + strings.ToLower(parsed.Host)
	if canonical != raw {
		return "", errors.New("inbox: website origin must use its canonical origin spelling")
	}
	return canonical, nil
}

func isLocalWebsiteHost(host string) bool {
	return strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || host == "127.0.0.1" || host == "::1"
}

type WebsiteSession struct {
	ID             string    `json:"session_id"`
	Token          string    `json:"token"`
	ConversationID string    `json:"conversation_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type WebsiteSessionScope struct {
	SessionID      string    `json:"session_id"`
	OrganizationID string    `json:"-"`
	AccountID      string    `json:"account_id"`
	ConversationID string    `json:"conversation_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type WebsiteMessage struct {
	ID        string    `json:"id"`
	Direction string    `json:"direction"`
	Body      string    `json:"body"`
	State     string    `json:"state,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type WebsiteMessagePage struct {
	Messages   []WebsiteMessage `json:"messages"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

// WebsiteService owns visitor session, inbound message, and visitor read
// persistence. It never accepts an email address or phone number as identity.
type WebsiteService struct {
	q              db.Querier
	tx             ReplyTransactions
	clk            clock.Clock
	allowLocalHTTP bool
}

func NewWebsiteService(q db.Querier, tx ReplyTransactions, clk clock.Clock, allowLocalHTTP ...bool) (*WebsiteService, error) {
	if q == nil || tx == nil || clk == nil {
		return nil, errors.New("inbox: website service needs database, transactions, and clock")
	}
	localHTTP := len(allowLocalHTTP) > 0 && allowLocalHTTP[0]
	return &WebsiteService{q: q, tx: tx, clk: clk, allowLocalHTTP: localHTTP}, nil
}

// CheckOrigin verifies a channel's current active state and allowlist. It is
// suitable for browser preflight requests that do not carry a visitor token.
func (s *WebsiteService) CheckOrigin(ctx context.Context, accountID, origin string) error {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return ErrWebsiteOriginDenied
	}
	var orgID string
	var settings []byte
	err = s.q.QueryRow(ctx, `SELECT a.org_id::text,a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id
		WHERE a.id=$1::uuid AND a.channel='website' AND a.provider=$2 AND a.status='active' AND o.status='active'`, accountID, websiteProvider).Scan(&orgID, &settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrWebsiteOriginDenied
	}
	if err != nil {
		return fmt.Errorf("inbox: load website origin policy: %w", err)
	}
	return websiteSettingsAllowOrigin(settings, canonical, s.allowLocalHTTP)
}

// CreateSession creates one isolated website conversation and random anonymous
// contact. The raw bearer token is returned once; only its SHA-256 is stored.
func (s *WebsiteService) CreateSession(ctx context.Context, accountID, origin string) (WebsiteSession, error) {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteSession{}, ErrWebsiteOriginDenied
	}
	token, err := ids.RandomToken(32)
	if err != nil {
		return WebsiteSession{}, fmt.Errorf("inbox: create website session token: %w", err)
	}
	sessionID, conversationID := ids.New(), ids.New()
	tokenHash := sha256.Sum256([]byte(token))
	expiresAt := s.clk.Now().UTC().Add(websiteSessionLifetime)
	var result WebsiteSession
	err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var orgID string
		var settings []byte
		if err := tx.QueryRow(ctx, `SELECT a.org_id::text,a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id
			WHERE a.id=$1::uuid AND a.channel='website' AND a.provider=$2 AND a.status='active' AND o.status='active' FOR SHARE OF a,o`, accountID, websiteProvider).Scan(&orgID, &settings); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrWebsiteOriginDenied
			}
			return fmt.Errorf("inbox: load website channel for session: %w", err)
		}
		if err := websiteSettingsAllowOrigin(settings, canonical, s.allowLocalHTTP); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('website-session-quota:' || $1, 0))`, accountID); err != nil {
			return fmt.Errorf("inbox: lock website session quota: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM website_sessions WHERE account_id=$1::uuid AND expires_at<=now()`, accountID); err != nil {
			return fmt.Errorf("inbox: remove expired website sessions: %w", err)
		}
		var activeSessions int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM website_sessions WHERE account_id=$1::uuid AND expires_at>now()`, accountID).Scan(&activeSessions); err != nil {
			return fmt.Errorf("inbox: count active website sessions: %w", err)
		}
		if activeSessions >= websiteMaxActiveSessions {
			return ErrWebsiteSessionLimit
		}
		if err := tx.QueryRow(ctx, `INSERT INTO conversations(id,org_id,account_id,channel,provider_thread_id,subject,status,last_message_at)
			VALUES($1::uuid,$2::uuid,$3::uuid,'website','website:'||$1::text,'Website inquiry','open',$4) RETURNING id::text`, conversationID, orgID, accountID, s.clk.Now().UTC()).Scan(&conversationID); err != nil {
			return fmt.Errorf("inbox: create website conversation: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO website_sessions(id,org_id,account_id,conversation_id,token_hash,origin,expires_at)
			VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7)`, sessionID, orgID, accountID, conversationID, tokenHash[:], canonical, expiresAt); err != nil {
			return fmt.Errorf("inbox: persist website session: %w", err)
		}
		sender := senderIdentity{kind: "provider_id", value: "website:" + sessionID, raw: "website:" + sessionID, channel: "website", displayName: "Website visitor"}
		if err := linkConversationContact(ctx, tx, orgID, conversationID, sender); err != nil {
			return err
		}
		result = WebsiteSession{ID: sessionID, Token: token, ConversationID: conversationID, ExpiresAt: expiresAt}
		return nil
	})
	if err != nil {
		return WebsiteSession{}, err
	}
	return result, nil
}

// ResolveSession verifies a visitor token, its bound origin, expiry, and the
// account's current active state and origin allowlist.
func (s *WebsiteService) ResolveSession(ctx context.Context, token, origin string) (WebsiteSessionScope, error) {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	return resolveWebsiteSession(ctx, s.q, tokenHash, canonical, false, s.allowLocalHTTP)
}

// RevokeSession removes the visitor bearer token after checking its origin.
func (s *WebsiteService) RevokeSession(ctx context.Context, token, origin string) error {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return ErrWebsiteSessionInvalid
	}
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM website_sessions WHERE id=$1::uuid`, scope.SessionID)
		return err
	})
}

func websiteTokenHash(token string) ([]byte, error) {
	if len(token) != 64 {
		return nil, ErrWebsiteSessionInvalid
	}
	decoded, err := hex.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return nil, ErrWebsiteSessionInvalid
	}
	hash := sha256.Sum256([]byte(token))
	return hash[:], nil
}

func resolveWebsiteSession(ctx context.Context, q db.Querier, tokenHash []byte, origin string, lock, allowLocalHTTP bool) (WebsiteSessionScope, error) {
	query := `SELECT ws.id::text,ws.org_id::text,ws.account_id::text,ws.conversation_id::text,ws.expires_at,a.settings
		FROM website_sessions ws JOIN channel_accounts a ON a.id=ws.account_id AND a.org_id=ws.org_id
		JOIN organizations o ON o.id=ws.org_id
		WHERE ws.token_hash=$1 AND ws.origin=$2 AND ws.expires_at>now()
		  AND a.channel='website' AND a.provider=$3 AND a.status='active' AND o.status='active'`
	if lock {
		query += ` FOR UPDATE OF ws`
	}
	var scope WebsiteSessionScope
	var settings []byte
	err := q.QueryRow(ctx, query, tokenHash, origin, websiteProvider).Scan(&scope.SessionID, &scope.OrganizationID, &scope.AccountID, &scope.ConversationID, &scope.ExpiresAt, &settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	if err != nil {
		return WebsiteSessionScope{}, fmt.Errorf("inbox: resolve website session: %w", err)
	}
	if err := websiteSettingsAllowOrigin(settings, origin, allowLocalHTTP); err != nil {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	if lock {
		if err := q.QueryRow(ctx, `SELECT a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id
			WHERE a.id=$1::uuid AND a.org_id=$2::uuid AND a.channel='website' AND a.provider=$3
			  AND a.status='active' AND o.status='active' FOR SHARE OF a,o`, scope.AccountID, scope.OrganizationID, websiteProvider).Scan(&settings); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
			}
			return WebsiteSessionScope{}, fmt.Errorf("inbox: lock active website channel: %w", err)
		}
		if err := websiteSettingsAllowOrigin(settings, origin, allowLocalHTTP); err != nil {
			return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
		}
	}
	return scope, nil
}

func websiteSettingsAllowOrigin(raw []byte, origin string, allowLocalHTTP bool) error {
	var settings WebsiteSettings
	if err := json.Unmarshal(raw, &settings); err != nil || len(settings.AllowedOrigins) == 0 || len(settings.AllowedOrigins) > 20 {
		return ErrWebsiteOriginDenied
	}
	for _, configured := range settings.AllowedOrigins {
		canonical, err := normalizeWebsiteOrigin(configured, allowLocalHTTP)
		if err == nil && canonical == origin {
			return nil
		}
	}
	return ErrWebsiteOriginDenied
}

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
		var savedHash []byte
		var savedMessageID string
		err = tx.QueryRow(ctx, `SELECT payload_hash,message_id::text FROM website_message_requests WHERE session_id=$1::uuid AND client_request_id=$2::uuid`, scope.SessionID, clientRequestID).Scan(&savedHash, &savedMessageID)
		if err == nil {
			if len(savedHash) != len(payloadHash) || !equalBytes(savedHash, payloadHash[:]) {
				return ErrWebsiteMessageConflict
			}
			if err := tx.QueryRow(ctx, `SELECT id::text,direction,body_text,COALESCE(delivery_status,''),sent_at FROM messages WHERE id=$1::uuid AND org_id=$2::uuid AND conversation_id=$3::uuid`, savedMessageID, scope.OrganizationID, scope.ConversationID).Scan(&message.ID, &message.Direction, &message.Body, &message.State, &message.CreatedAt); err != nil {
				return fmt.Errorf("inbox: read replayed website message: %w", err)
			}
			replayed = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("inbox: check website request replay: %w", err)
		}
		var accountAddress string
		if err := tx.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid`, scope.AccountID, scope.OrganizationID).Scan(&accountAddress); err != nil {
			return err
		}
		var lockedConversation string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$3::uuid AND channel='website' FOR UPDATE`, scope.ConversationID, scope.OrganizationID, scope.AccountID).Scan(&lockedConversation); err != nil {
			return ErrWebsiteSessionInvalid
		}
		now := s.clk.Now().UTC()
		visitorAddress := "visitor:" + scope.SessionID
		if err := tx.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,headers,from_addr,from_name,to_addrs,body_text,sent_at,received_at)
			VALUES($1::uuid,$2::uuid,$3::uuid,'inbound','website',jsonb_build_object('website_session_id',$4::text),$5,'Website visitor',ARRAY[$6]::citext[],$7,$8,$8)
			RETURNING id::text`, scope.OrganizationID, scope.ConversationID, scope.AccountID, scope.SessionID, visitorAddress, accountAddress, body, now).Scan(&message.ID); err != nil {
			return fmt.Errorf("inbox: insert website inbound message: %w", err)
		}
		if err := reopenConversationForInbound(ctx, tx, scope.OrganizationID, scope.ConversationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,unread_count=unread_count+1,
			last_message_at=GREATEST(COALESCE(last_message_at,$2),$2),first_inbound_at=LEAST(COALESCE(first_inbound_at,$2),$2)
			WHERE id=$1::uuid AND org_id=$3::uuid`, scope.ConversationID, now, scope.OrganizationID); err != nil {
			return fmt.Errorf("inbox: update website conversation counters: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO website_message_requests(session_id,client_request_id,org_id,account_id,conversation_id,payload_hash,message_id)
			VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7::uuid)`, scope.SessionID, clientRequestID, scope.OrganizationID, scope.AccountID, scope.ConversationID, payloadHash[:], message.ID); err != nil {
			return fmt.Errorf("inbox: record website request idempotency: %w", err)
		}
		if err := applyEscalationRules(ctx, tx, scope.OrganizationID, scope.ConversationID, message.ID, body); err != nil {
			return err
		}
		message.Direction, message.Body, message.State, message.CreatedAt = "inbound", body, "received", now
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
		var beforeAt any
		var beforeID any
		if before != "" {
			at, id, err := decodeWebsiteCursor(before)
			if err != nil {
				return ErrWebsiteInvalidCursor
			}
			beforeAt, beforeID = at, id
		}
		rows, err := tx.Query(ctx, `SELECT id::text,direction,body_text,COALESCE(delivery_status,''),sent_at
			FROM messages WHERE org_id=$1::uuid AND account_id=$2::uuid AND conversation_id=$3::uuid AND channel='website'
			  AND (direction='inbound' OR delivery_status IN ('submitted','accepted_by_provider','delivered','read'))
			  AND ($4::timestamptz IS NULL OR (sent_at,id)<($4::timestamptz,$5::uuid))
			ORDER BY sent_at DESC,id DESC LIMIT $6`, scope.OrganizationID, scope.AccountID, scope.ConversationID, beforeAt, beforeID, limit+1)
		if err != nil {
			return fmt.Errorf("inbox: list website messages: %w", err)
		}
		var all []WebsiteMessage
		for rows.Next() {
			var item WebsiteMessage
			if err := rows.Scan(&item.ID, &item.Direction, &item.Body, &item.State, &item.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			all = append(all, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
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
