package handling

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// ApplyKnownAnswers runs before optional model generation, with no provider or
// model dependency. Exact matching uses the database's canonical normalizer.
// The conversation lock plus unique draft source prevents two response paths.
func ApplyKnownAnswers(ctx context.Context, q db.Querier, tx Transactions, replies ReplyLocker, limit int) (int, error) {
	if limit < 1 {
		return 0, errors.New("known answers: limit must be positive")
	}
	repo := KnownAnswerRepository{}
	items, err := repo.ListCandidates(ctx, q, limit)
	if err != nil {
		return 0, fmt.Errorf("known answers: find messages: %w", err)
	}
	if replies == nil {
		return 0, errors.New("known answers: reply locker is required")
	}
	count := 0
	for _, item := range items {
		saved := false
		err = tx.Tx(ctx, func(ctx context.Context, q db.Querier) error {
			locked, err := replies.LockReplyContext(ctx, q, item.Org, item.Conversation, "")
			if errors.Is(err, ErrOrganizationInactive) {
				return nil
			}
			if err != nil {
				return err
			}
			if locked.LatestInboundID != item.Message {
				return nil
			}
			resolver, err := NewPostgresResolver(q)
			if err != nil {
				return err
			}
			decision, err := resolver.Resolve(ctx, item.Org, item.Conversation, item.Message)
			if err != nil {
				return err
			}
			if decision.Path != PathKnownAnswer {
				return nil
			}
			// Lock the policy and assignment before reading answer content. All policy
			// writes replace answers in the same transaction under this parent lock.
			policyID, err := repo.LockCurrentPolicy(ctx, q, KnownAnswerScope{OrganizationID: item.Org, ConversationID: item.Conversation})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			answer, err := repo.FindExactAnswer(ctx, q, ExactAnswerInput{Scope: KnownAnswerScope{OrganizationID: item.Org, ConversationID: item.Conversation}, MessageID: item.Message, PolicyID: policyID})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			state, request := "not_applicable", ""
			if answer.Mode == "safe_auto" {
				state = "queued"
				request = ids.New()
			}
			digest := sha256.Sum256([]byte(answer.Reply))
			saved, err = repo.InsertDraft(ctx, q, KnownAnswerDraftInput{Scope: KnownAnswerScope{OrganizationID: item.Org, ConversationID: item.Conversation}, MessageID: item.Message, Reply: answer.Reply, ContentHash: hex.EncodeToString(digest[:]), AutoReplyState: state, AutoRequestID: request, PolicySnapshot: answer.Snapshot})
			return err
		})
		if err != nil {
			return count, fmt.Errorf("known answers: save answer: %w", err)
		}
		if saved {
			count++
		}
	}
	return count, nil
}
