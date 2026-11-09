package conversations

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInactiveAssignee = errors.New("conversations: assignee is not an active workspace member")
	ErrInboxNotFound    = errors.New("conversations: conversation not found")
)

type InboxRepository interface {
	List(context.Context, string, string, ListFilter, int) (Page, error)
	Detail(context.Context, string, string) (Detail, error)
	MarkRead(context.Context, string, string, string) error
	Update(context.Context, string, string, UpdateInput) (UpdateResult, error)
}

type Inbox struct{ repository InboxRepository }

func NewInbox(repository InboxRepository) (*Inbox, error) {
	if repository == nil {
		return nil, errors.New("conversations: inbox repository is required")
	}
	return &Inbox{repository: repository}, nil
}

func (i *Inbox) List(ctx context.Context, org, user string, filter ListFilter) (Page, error) {
	return i.repository.List(ctx, org, user, filter, 200)
}

func (i *Inbox) Detail(ctx context.Context, org, user, id string) (Detail, error) {
	if err := i.repository.MarkRead(ctx, org, id, user); err != nil {
		return Detail{}, err
	}
	return i.repository.Detail(ctx, org, id)
}

func (i *Inbox) Update(ctx context.Context, org, id string, input UpdateInput) (UpdateResult, error) {
	if input.Status == nil && input.AssigneeUserID == nil && input.HumanTakeover == nil && input.Priority == nil {
		return UpdateResult{}, errors.New("conversations: empty update")
	}
	if input.Status != nil && !validConversationStatus(*input.Status) {
		return UpdateResult{}, errors.New("conversations: unsupported status")
	}
	if input.Priority != nil && !validPriority(*input.Priority) {
		return UpdateResult{}, errors.New("conversations: unsupported priority")
	}
	return i.repository.Update(ctx, org, id, input)
}

func validConversationStatus(value string) bool {
	switch value {
	case "open", "waiting_customer", "needs_attention", "resolved", "archived":
		return true
	}
	return false
}

func validPriority(value string) bool {
	switch value {
	case "low", "normal", "high", "urgent":
		return true
	}
	return false
}

func ServiceWindowOpen(lastInbound *time.Time, now time.Time) bool {
	return lastInbound != nil && now.UTC().Sub(lastInbound.UTC()) < 24*time.Hour
}
