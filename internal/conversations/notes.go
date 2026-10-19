package conversations

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var (
	ErrNoteInvalid   = errors.New("a note needs a valid request id and 1 to 5000 characters")
	ErrNoteConflict  = errors.New("this note request id was already used with different content or mentions")
	ErrNoteNotFound  = errors.New("conversation not found")
	ErrNoteForbidden = errors.New("active workspace membership is required")
)

// ConversationNote is staff-only text. It is never a message or AI knowledge.
type ConversationNote struct {
	ID               string    `json:"id"`
	AuthorUserID     string    `json:"author_user_id"`
	AuthorName       string    `json:"author_name"`
	Body             string    `json:"body"`
	CreatedAt        time.Time `json:"created_at"`
	MentionedUserIDs []string  `json:"mentioned_user_ids"`
}

type NotePage struct {
	Items      []ConversationNote `json:"items"`
	NextCursor string             `json:"next_cursor"`
}

// NoteService owns private note persistence and retry identity.
type NoteService struct {
	q  db.Querier
	tx NoteTransactions
}

type NoteTransactions interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

func NewNoteService(q db.Querier, tx NoteTransactions) (*NoteService, error) {
	if q == nil || tx == nil {
		return nil, errors.New("conversations: notes require database and transactions")
	}
	return &NoteService{q: q, tx: tx}, nil
}

// Add serializes membership changes with the write. Identical retries read the
// existing immutable record; another payload under that identity is a conflict.
func (s *NoteService) Add(ctx context.Context, org, conversation, author, requestID, body string) (ConversationNote, bool, error) {
	return s.AddWithMentions(ctx, org, conversation, author, requestID, body, nil)
}

func (s *NoteService) AddWithMentions(ctx context.Context, org, conversation, author, requestID, body string, mentions []string) (ConversationNote, bool, error) {
	body = strings.TrimSpace(body)
	if ids.Validate(requestID) != nil || !utf8.ValidString(body) || strings.ContainsRune(body, 0) || utf8.RuneCountInString(body) < 1 || utf8.RuneCountInString(body) > 5000 {
		return ConversationNote{}, false, ErrNoteInvalid
	}
	mentionSet := make(map[string]bool, len(mentions))
	normalizedMentions := make([]string, 0, len(mentions))
	for _, target := range mentions {
		if ids.Validate(target) != nil {
			return ConversationNote{}, false, ErrNoteInvalid
		}
		if !mentionSet[target] {
			mentionSet[target] = true
			normalizedMentions = append(normalizedMentions, target)
		}
	}
	sort.Strings(normalizedMentions)
	var note ConversationNote
	created := false
	repository := noteRepository{q: s.q}
	err := s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := repository.lockAuthor(ctx, tx, org, author); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoteForbidden
			}
			return err
		}
		if err := repository.lockConversation(ctx, tx, org, conversation); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoteNotFound
			}
			return err
		}
		var err error
		note, created, err = repository.createOrFind(ctx, tx, noteIdentity{OrganizationID: org, ConversationID: conversation, AuthorID: author, RequestID: requestID, Body: body})
		if err != nil {
			return err
		}
		if note.Body != body {
			return ErrNoteConflict
		}
		if !created {
			existing, err := repository.mentionedUsers(ctx, tx, org, note.ID)
			if err != nil {
				return err
			}
			if len(existing) != len(normalizedMentions) {
				return ErrNoteConflict
			}
			for i := range existing {
				if existing[i] != normalizedMentions[i] {
					return ErrNoteConflict
				}
			}
			note.MentionedUserIDs = existing
			return nil
		}
		// Mention targets are checked while the membership rows are locked, then
		// persisted and notified in this transaction. Identical retries do not
		// create duplicate notification rows.
		for _, target := range normalizedMentions {
			active, err := repository.activeMember(ctx, tx, org, target)
			if err != nil {
				return err
			}
			if !active {
				return ErrNoteForbidden
			}
			if err := repository.addMention(ctx, tx, org, note.ID, conversation, target); err != nil {
				return err
			}
			if err := repository.notifyMention(ctx, tx, org, note.ID, conversation, target); err != nil {
				return err
			}
			note.MentionedUserIDs = append(note.MentionedUserIDs, target)
		}
		return nil
	})
	if err != nil {
		return ConversationNote{}, false, fmt.Errorf("conversations: add note: %w", err)
	}
	return note, created, nil
}

// List returns newest first, with an exclusive (timestamp, UUID) page boundary.
// It does not mark a customer conversation read or mutate its status.
func (s *NoteService) List(ctx context.Context, org, conversation, before string, limit int) (NotePage, error) {
	if limit < 1 || limit > 100 {
		return NotePage{}, ErrNoteInvalid
	}
	var at time.Time
	var id string
	if before != "" {
		var err error
		at, id, err = decodeNoteCursor(before)
		if err != nil {
			return NotePage{}, err
		}
	}
	repository := noteRepository{q: s.q}
	found, err := repository.conversationExists(ctx, org, conversation)
	if err != nil {
		return NotePage{}, err
	}
	if !found {
		return NotePage{}, ErrNoteNotFound
	}
	items, err := repository.list(ctx, notePageQuery{OrganizationID: org, ConversationID: conversation, CursorID: id, CursorAt: at, Limit: limit + 1})
	if err != nil {
		return NotePage{}, fmt.Errorf("conversations: list notes: %w", err)
	}
	page := NotePage{Items: items}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = encodeNoteCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func encodeNoteCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id))
}
func decodeNoteCursor(raw string) (time.Time, string, error) {
	if len(raw) > 200 {
		return time.Time{}, "", ErrNoteInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, "", ErrNoteInvalid
	}
	parts := strings.Split(string(data), "|")
	if len(parts) != 2 || ids.Validate(parts[1]) != nil {
		return time.Time{}, "", ErrNoteInvalid
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", ErrNoteInvalid
	}
	return at, parts[1], nil
}
