package website

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// CreateSession starts one anonymous visitor conversation. The opaque token is
// returned once and stored only as a hash with a fixed expiry.
func (s *WebsiteService) CreateSession(ctx context.Context, accountID, origin string) (WebsiteSession, error) {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteSession{}, ErrWebsiteOriginDenied
	}
	token, err := ids.RandomToken(32)
	if err != nil {
		return WebsiteSession{}, fmt.Errorf("website: create visitor token: %w", err)
	}
	sessionID, conversationID, visitorID := ids.New(), ids.New(), ids.New()
	tokenHash := sha256.Sum256([]byte(token))
	expiresAt := s.clk.Now().UTC().Add(websiteSessionLifetime)
	var result WebsiteSession
	err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		channel, err := (websiteRepository{}).ActiveChannel(ctx, tx, accountID, true)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrWebsiteOriginDenied
			}
			return fmt.Errorf("website: load channel for visitor: %w", err)
		}
		if err := websiteSettingsAllowOrigin(channel.Settings, canonical, s.allowLocalHTTP); err != nil {
			return err
		}
		if err := enforceWebsiteSessionLimit(ctx, tx, accountID); err != nil {
			return err
		}
		conversationID, err = (websiteRepository{}).InsertConversation(ctx, tx, conversationID, channel.OrganizationID, accountID, s.clk.Now().UTC())
		if err != nil {
			return fmt.Errorf("website: create visitor conversation: %w", err)
		}
		if err := (websiteRepository{}).InsertVisitor(ctx, tx, visitorID, channel.OrganizationID, accountID, conversationID, canonical, tokenHash[:]); err != nil {
			return fmt.Errorf("website: persist visitor: %w", err)
		}
		if err := (websiteRepository{}).InsertSession(ctx, tx, sessionID, channel.OrganizationID, accountID, conversationID, tokenHash[:], canonical, expiresAt, visitorID); err != nil {
			return fmt.Errorf("website: persist visitor token: %w", err)
		}
		if err := (websiteRepository{}).UpdateWidgetOrigin(ctx, tx, accountID, canonical, s.clk.Now().UTC()); err != nil {
			return fmt.Errorf("website: record visit: %w", err)
		}
		contact := conversations.ContactIdentifier{Kind: "provider_id", Value: "website:" + sessionID, Raw: "website:" + sessionID, Channel: "website", DisplayName: "Website visitor"}
		if err := s.ingest.LinkContact(ctx, tx, channel.OrganizationID, conversationID, contact); err != nil {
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

// ResumeSession verifies and returns the same visitor token; resuming never
// rotates the credential or extends its original expiry.
func (s *WebsiteService) ResumeSession(ctx context.Context, accountID, origin, token string) (WebsiteSession, error) {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteSession{}, ErrWebsiteSessionInvalid
	}
	tokenHash, err := websiteTokenHash(token)
	if err != nil {
		return WebsiteSession{}, ErrWebsiteSessionInvalid
	}
	var result WebsiteSession
	err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		scope, err := resolveWebsiteSession(ctx, tx, tokenHash, canonical, true, s.allowLocalHTTP)
		if err != nil {
			return s.restoreExpiredAccessSession(ctx, tx, accountID, canonical, tokenHash, &result)
		}
		if scope.AccountID != accountID {
			return ErrWebsiteSessionInvalid
		}
		if scope.VisitorID != "" {
			if err := (websiteRepository{}).TouchVisitor(ctx, tx, scope.VisitorID); err != nil {
				return err
			}
		}
		err = (websiteRepository{}).UpdateWidgetOrigin(ctx, tx, accountID, origin, s.clk.Now().UTC())
		result = WebsiteSession{ID: scope.SessionID, Token: token, ConversationID: scope.ConversationID, ExpiresAt: scope.ExpiresAt}
		return err
	})
	if err != nil {
		return WebsiteSession{}, err
	}
	return result, nil
}

// restoreExpiredAccessSession uses the visitor's durable resume credential to
// issue a fresh short-lived access token after its prior access session expires.
func (s *WebsiteService) restoreExpiredAccessSession(ctx context.Context, tx db.Querier, accountID, origin string, resumeHash []byte, result *WebsiteSession) error {
	visitor, err := (websiteRepository{}).RestoreVisitor(ctx, tx, accountID, origin, resumeHash)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && visitor.Revoked {
		return ErrWebsiteSessionInvalid
	}
	if err != nil {
		return fmt.Errorf("website: restore expired visitor access: %w", err)
	}
	if err := websiteSettingsAllowOrigin(visitor.Settings, origin, s.allowLocalHTTP); err != nil {
		return ErrWebsiteSessionInvalid
	}
	newToken, err := ids.RandomToken(32)
	if err != nil {
		return fmt.Errorf("website: issue visitor access token: %w", err)
	}
	newHash := sha256.Sum256([]byte(newToken))
	sessionID := ids.New()
	expiresAt := s.clk.Now().UTC().Add(websiteSessionLifetime)
	if err := (websiteRepository{}).DeleteExpiredVisitorSessions(ctx, tx, visitor.VisitorID); err != nil {
		return fmt.Errorf("website: remove expired visitor access: %w", err)
	}
	if err := (websiteRepository{}).InsertSession(ctx, tx, sessionID, visitor.OrganizationID, accountID, visitor.ConversationID, newHash[:], origin, expiresAt, visitor.VisitorID); err != nil {
		return fmt.Errorf("website: persist restored visitor access: %w", err)
	}
	if err := (websiteRepository{}).UpdateResumeHash(ctx, tx, visitor.VisitorID, newHash[:]); err != nil {
		return fmt.Errorf("website: update restored visitor activity: %w", err)
	}
	if err := (websiteRepository{}).UpdateWidgetOrigin(ctx, tx, accountID, origin, s.clk.Now().UTC()); err != nil {
		return err
	}
	*result = WebsiteSession{ID: sessionID, Token: newToken, ConversationID: visitor.ConversationID, ExpiresAt: expiresAt}
	return nil
}

func enforceWebsiteSessionLimit(ctx context.Context, tx db.Querier, accountID string) error {
	repo := websiteRepository{}
	if err := repo.LockSessionQuota(ctx, tx, accountID); err != nil {
		return fmt.Errorf("website: lock visitor quota: %w", err)
	}
	if err := repo.DeleteExpiredAccountSessions(ctx, tx, accountID); err != nil {
		return fmt.Errorf("website: remove expired visitor tokens: %w", err)
	}
	active, err := repo.CountActiveSessions(ctx, tx, accountID)
	if err != nil {
		return fmt.Errorf("website: count active visitor tokens: %w", err)
	}
	if active >= websiteMaxActiveSessions {
		return ErrWebsiteSessionLimit
	}
	return nil
}
