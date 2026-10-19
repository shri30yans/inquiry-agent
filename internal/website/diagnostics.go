package website

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// RevokeVisitor disables a conversation's resume credential and all access sessions.
func (s *WebsiteService) RevokeVisitor(ctx context.Context, orgID, conversationID string) error {
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		result, err := (websiteRepository{}).RevokeConversationVisitor(ctx, tx, orgID, conversationID)
		if err != nil {
			return fmt.Errorf("website: revoke website visitor: %w", err)
		}
		if result.RowsAffected() == 0 {
			return ErrWebsiteSessionInvalid
		}
		if err := (websiteRepository{}).DeleteConversationSessions(ctx, tx, orgID, conversationID); err != nil {
			return fmt.Errorf("website: remove revoked website access sessions: %w", err)
		}
		return nil
	})
}

// WebsiteDiagnostics returns only channel-level installation telemetry.
type WebsiteDiagnostics struct {
	LastSeenOrigin   string     `json:"last_seen_origin,omitempty"`
	LastSeenAt       *time.Time `json:"last_seen_at,omitempty"`
	OriginRejections int64      `json:"origin_rejections"`
}

func (s *WebsiteService) Diagnostics(ctx context.Context, orgID, accountID string) (WebsiteDiagnostics, error) {
	out, err := (websiteRepository{}).ReadDiagnostics(ctx, s.q, orgID, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrWebsiteSessionInvalid
	}
	if err != nil {
		return out, fmt.Errorf("website: read website diagnostics: %w", err)
	}
	return out, nil
}
func (s *WebsiteService) RecordOriginRejection(ctx context.Context, accountID string) {
	_ = (websiteRepository{}).RecordOriginRejection(ctx, s.q, accountID)
}
