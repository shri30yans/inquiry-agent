package handling

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type KnownAnswer struct {
	Name    string   `json:"name"`
	Phrases []string `json:"phrases"`
	Reply   string   `json:"reply"`
}

func ValidateKnownAnswers(items []KnownAnswer) error {
	if len(items) > 30 {
		return errors.New("a policy supports up to 30 known answers")
	}
	seen := map[string]bool{}
	for _, item := range items {
		if n := utf8.RuneCountInString(strings.TrimSpace(item.Name)); n < 1 || n > 120 {
			return errors.New("known answer name must be between 1 and 120 characters")
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(item.Reply)); n < 1 || n > 800 {
			return errors.New("known answer reply must be between 1 and 800 characters")
		}
		if len(item.Phrases) < 1 || len(item.Phrases) > 20 {
			return errors.New("each known answer needs 1 to 20 exact phrases")
		}
		for _, phrase := range item.Phrases {
			normalized := strings.ToLower(strings.Join(strings.Fields(phrase), " "))
			if normalized == "" || utf8.RuneCountInString(phrase) > 300 {
				return errors.New("known answer phrases must be between 1 and 300 characters")
			}
			if seen[normalized] {
				return errors.New("each phrase can match only one known answer in a policy")
			}
			seen[normalized] = true
		}
	}
	return nil
}

// The policy row is already write-locked by create/update. Answers commit with it.
func ReplaceKnownAnswers(ctx context.Context, tx db.Querier, org, policy string, items []KnownAnswer) error {
	if err := (PolicyAnswersRepository{}).DeleteKnownAnswers(ctx, tx, PolicyAnswersScope{OrganizationID: org, PolicyID: policy}); err != nil {
		return err
	}
	for _, item := range items {
		answer, err := (PolicyAnswersRepository{}).InsertKnownAnswer(ctx, tx, InsertKnownAnswerInput{OrganizationID: org, PolicyID: policy, Name: strings.TrimSpace(item.Name), Reply: strings.TrimSpace(item.Reply)})
		if err != nil {
			return err
		}
		for _, phrase := range item.Phrases {
			if err := (PolicyAnswersRepository{}).InsertKnownAnswerPhrase(ctx, tx, InsertKnownAnswerPhraseInput{OrganizationID: org, PolicyID: policy, AnswerID: answer, Phrase: strings.TrimSpace(phrase)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func IsCheckViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23514"
}

var ErrPolicyEscalationNotFound = errors.New("an escalation rule does not belong to this account")

func ReplacePolicyEscalations(ctx context.Context, tx db.Querier, org, policy string, rules []string) error {
	if err := (PolicyAnswersRepository{}).DeletePolicyEscalations(ctx, tx, PolicyAnswersScope{OrganizationID: org, PolicyID: policy}); err != nil {
		return err
	}
	for _, rule := range rules {
		result, err := (PolicyAnswersRepository{}).InsertPolicyEscalation(ctx, tx, InsertPolicyEscalationInput{OrganizationID: org, PolicyID: policy, RuleID: rule})
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ErrPolicyEscalationNotFound
		}
	}
	return nil
}

func PolicyConflictMessage(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "policy_known_answer_phrases_pkey" {
		return "each phrase can match only one known answer in a policy"
	}
	return "a response policy with this name already exists in this account"
}
