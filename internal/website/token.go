package website

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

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
		repo := websiteRepository{}
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return err
		}
		if scope.VisitorID != "" {
			if err = repo.RevokeVisitor(ctx, tx, scope.VisitorID); err != nil {
				return err
			}
			err = repo.DeleteVisitorSessions(ctx, tx, scope.VisitorID)
		} else {
			err = repo.DeleteSession(ctx, tx, scope.SessionID)
		}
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
	repo := websiteRepository{}
	record, err := repo.ResolveSession(ctx, q, tokenHash, origin, lock)
	scope, settings := record.Scope, record.Settings
	if errors.Is(err, pgx.ErrNoRows) {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	if err != nil {
		return WebsiteSessionScope{}, fmt.Errorf("website: resolve website session: %w", err)
	}
	if lock && scope.VisitorID != "" {
		revoked, err := repo.LockVisitor(ctx, q, scope.VisitorID)
		if err != nil {
			return WebsiteSessionScope{}, fmt.Errorf("website: lock website visitor: %w", err)
		}
		if revoked {
			return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
		}
	}
	if err := websiteSettingsAllowOrigin(settings, origin, allowLocalHTTP); err != nil {
		return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
	}
	if lock {
		settings, err = repo.LockActiveChannel(ctx, q, scope.AccountID, scope.OrganizationID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return WebsiteSessionScope{}, ErrWebsiteSessionInvalid
			}
			return WebsiteSessionScope{}, fmt.Errorf("website: lock active website channel: %w", err)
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
