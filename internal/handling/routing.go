package handling

import (
	"context"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type escalationRule struct {
	ID, Name, MatchText, AssigneeID string
	SLAMinutes                      int
}

func ApplyEscalationRules(ctx context.Context, tx db.Querier, orgID, conversationID, messageID, searchableText string) error {
	if strings.TrimSpace(searchableText) == "" {
		return nil
	}
	repo := RoutingRepository{}
	live, err := repo.IsLiveInbound(ctx, tx, LiveInboundInput{MessageID: messageID, OrganizationID: orgID})
	if err != nil {
		return err
	}
	if !live {
		return nil
	}
	rules, err := repo.ListApplicableRules(ctx, tx, RoutingScope{OrganizationID: orgID, ConversationID: conversationID})
	if err != nil {
		return err
	}
	content := strings.ToLower(searchableText)
	var matched *escalationRule
	for i := range rules {
		if strings.Contains(content, strings.ToLower(rules[i].MatchText)) {
			matched = &rules[i]
			break
		}
	}
	if matched == nil {
		return nil
	}
	previousID, err := repo.LockAssignee(ctx, tx, RoutingScope{OrganizationID: orgID, ConversationID: conversationID})
	if err != nil {
		return err
	}
	assignedID, err := repo.TakeOver(ctx, tx, TakeoverInput{Scope: RoutingScope{OrganizationID: orgID, ConversationID: conversationID}, AssigneeID: matched.AssigneeID})
	if err != nil {
		return err
	}
	prev, assigned := "", ""
	if previousID != nil {
		prev = *previousID
	}
	if assignedID != nil {
		assigned = *assignedID
	}
	if prev != assigned {
		if err = repo.RecordAssignment(ctx, tx, AssignmentEventInput{OrganizationID: orgID, ConversationID: conversationID, PreviousUserID: prev, AssignedUserID: assigned}); err != nil {
			return err
		}
	}
	return repo.InsertEscalation(ctx, tx, RoutingEscalationInput{OrganizationID: orgID, ConversationID: conversationID, MessageID: messageID, RuleID: matched.ID, Reason: "Message matched escalation rule: " + matched.Name, SLAMinutes: matched.SLAMinutes})
}
