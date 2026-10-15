package workflows

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const Schema = "inbound.v1"

type Definition struct {
	Schema      string      `json:"schema"`
	Trigger     Trigger     `json:"trigger"`
	MatchMode   string      `json:"match_mode"`
	Conditions  []Condition `json:"conditions"`
	Actions     []Action    `json:"actions"`
	ElseActions []Action    `json:"else_actions,omitempty"`
}

type Trigger struct {
	Type     string   `json:"type"`
	Channels []string `json:"channels"`
}

type Condition struct {
	Key   string `json:"key"`
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type Action struct {
	Key        string `json:"key"`
	Type       string `json:"type"`
	UserID     string `json:"user_id,omitempty"`
	Reason     string `json:"reason,omitempty"`
	SLAMinutes int    `json:"sla_minutes,omitempty"`
	Title      string `json:"title,omitempty"`
}

type Input struct {
	Channel string `json:"channel"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type ConditionResult struct {
	Key    string `json:"key"`
	Field  string `json:"field"`
	Op     string `json:"op"`
	Value  string `json:"value"`
	Actual string `json:"actual"`
	Passed bool   `json:"passed"`
}

type Evaluation struct {
	Matched    bool              `json:"matched"`
	ShouldRun  bool              `json:"should_run"`
	Branch     string            `json:"branch"`
	Conditions []ConditionResult `json:"conditions"`
	Actions    []Action          `json:"actions"`
}

func NormalizeAndValidate(definition Definition) (Definition, error) {
	definition.Schema = strings.TrimSpace(definition.Schema)
	if definition.Schema == "" {
		definition.Schema = Schema
	}
	if definition.Schema != Schema {
		return Definition{}, fmt.Errorf("unsupported automation definition schema %q", definition.Schema)
	}
	if definition.Trigger.Type == "" {
		definition.Trigger.Type = "inbound_message"
	}
	if definition.Trigger.Type != "inbound_message" {
		return Definition{}, errors.New("this automation must start with an incoming customer message")
	}
	channels := make([]string, 0, len(definition.Trigger.Channels))
	seenChannels := map[string]bool{}
	for _, channel := range definition.Trigger.Channels {
		channel = strings.TrimSpace(channel)
		if channel != "email" && channel != "whatsapp" && channel != "website" {
			return Definition{}, fmt.Errorf("unsupported automation channel %q", channel)
		}
		if !seenChannels[channel] {
			channels = append(channels, channel)
			seenChannels[channel] = true
		}
	}
	if len(channels) == 0 {
		return Definition{}, errors.New("select at least one connected message channel")
	}
	definition.Trigger.Channels = channels
	definition.MatchMode = strings.TrimSpace(definition.MatchMode)
	if definition.MatchMode == "" {
		definition.MatchMode = "all"
	}
	if definition.MatchMode != "all" && definition.MatchMode != "any" {
		return Definition{}, errors.New("condition matching must be all or any")
	}
	if len(definition.Conditions) > 8 {
		return Definition{}, errors.New("an automation can have at most eight conditions")
	}
	keys := map[string]bool{}
	for i := range definition.Conditions {
		condition := &definition.Conditions[i]
		condition.Key = strings.TrimSpace(condition.Key)
		condition.Field = strings.TrimSpace(condition.Field)
		condition.Op = strings.TrimSpace(condition.Op)
		condition.Value = strings.TrimSpace(condition.Value)
		if condition.Key == "" {
			condition.Key = fmt.Sprintf("condition_%d", i+1)
		}
		if !validKey(condition.Key) || keys[condition.Key] {
			return Definition{}, fmt.Errorf("condition %d has an invalid or duplicate key", i+1)
		}
		keys[condition.Key] = true
		if condition.Field != "message_body" && condition.Field != "subject" {
			return Definition{}, fmt.Errorf("condition %q uses an unsupported field", condition.Key)
		}
		if condition.Op != "contains" && condition.Op != "equals" {
			return Definition{}, fmt.Errorf("condition %q uses an unsupported comparison", condition.Key)
		}
		if condition.Value == "" || len([]rune(condition.Value)) > 300 {
			return Definition{}, fmt.Errorf("condition %q needs a match value up to 300 characters", condition.Key)
		}
	}
	if len(definition.ElseActions) > 0 && len(definition.Conditions) == 0 {
		return Definition{}, errors.New("an else branch requires at least one condition")
	}
	keys = map[string]bool{}
	if err := normalizeActions(definition.Actions, "then", true, keys); err != nil {
		return Definition{}, err
	}
	if err := normalizeActions(definition.ElseActions, "else", false, keys); err != nil {
		return Definition{}, err
	}
	return definition, nil
}

func normalizeActions(actions []Action, branch string, required bool, keys map[string]bool) error {
	if (required && len(actions) == 0) || len(actions) > 5 {
		return fmt.Errorf("the %s branch must have between one and five actions", branch)
	}
	escalations := 0
	for i := range actions {
		action := &actions[i]
		action.Key = strings.TrimSpace(action.Key)
		action.Type = strings.TrimSpace(action.Type)
		if action.Key == "" {
			action.Key = fmt.Sprintf("%s_action_%d", branch, i+1)
		}
		if !validKey(action.Key) || keys[action.Key] {
			return fmt.Errorf("%s action %d has an invalid or duplicate key", branch, i+1)
		}
		keys[action.Key] = true
		switch action.Type {
		case "assign_conversation":
			action.UserID = strings.TrimSpace(action.UserID)
			if ids.Validate(action.UserID) != nil {
				return fmt.Errorf("action %q needs a valid workspace member", action.Key)
			}
		case "escalate_conversation":
			escalations++
			action.Reason = strings.TrimSpace(action.Reason)
			action.UserID = strings.TrimSpace(action.UserID)
			if len(action.Reason) == 0 || len(action.Reason) > 500 {
				return fmt.Errorf("action %q needs an escalation reason up to 500 characters", action.Key)
			}
			if action.SLAMinutes < 0 || action.SLAMinutes > 10080 {
				return fmt.Errorf("action %q has an invalid response SLA", action.Key)
			}
			if action.UserID != "" && ids.Validate(action.UserID) != nil {
				return fmt.Errorf("action %q has an invalid assignee", action.Key)
			}
		case "create_lead":
			action.Title = strings.TrimSpace(action.Title)
			action.UserID = strings.TrimSpace(action.UserID)
			if len(action.Title) == 0 || len(action.Title) > 200 {
				return fmt.Errorf("action %q needs a lead title up to 200 characters", action.Key)
			}
			if action.UserID != "" && ids.Validate(action.UserID) != nil {
				return fmt.Errorf("action %q has an invalid lead owner", action.Key)
			}
		default:
			return fmt.Errorf("action %q uses unsupported action type %q", action.Key, action.Type)
		}
	}
	if escalations > 1 {
		return fmt.Errorf("the %s branch can escalate a conversation only once", branch)
	}
	return nil
}

func validKey(value string) bool {
	if len(value) > 64 || value == "" {
		return false
	}
	for i, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (i > 0 && r == '_') {
			continue
		}
		return false
	}
	return true
}

func Checksum(definition Definition) (Definition, []byte, string, error) {
	normalized, err := NormalizeAndValidate(definition)
	if err != nil {
		return Definition{}, nil, "", err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return Definition{}, nil, "", err
	}
	digest := sha256.Sum256(data)
	return normalized, data, hex.EncodeToString(digest[:]), nil
}

func Evaluate(definition Definition, input Input) Evaluation {
	input.Channel = strings.ToLower(strings.TrimSpace(input.Channel))
	evaluation := Evaluation{Matched: false, ShouldRun: false, Branch: "none", Conditions: make([]ConditionResult, 0, len(definition.Conditions))}
	channelMatch := false
	for _, channel := range definition.Trigger.Channels {
		if channel == input.Channel {
			channelMatch = true
			break
		}
	}
	conditionsPass := len(definition.Conditions) == 0
	if len(definition.Conditions) > 0 {
		conditionsPass = definition.MatchMode == "all"
	}
	for _, condition := range definition.Conditions {
		actual := input.Body
		if condition.Field == "subject" {
			actual = input.Subject
		}
		var passed bool
		if condition.Op == "equals" {
			passed = strings.EqualFold(strings.TrimSpace(actual), condition.Value)
		} else {
			passed = strings.Contains(strings.ToLower(actual), strings.ToLower(condition.Value))
		}
		evaluation.Conditions = append(evaluation.Conditions, ConditionResult{Key: condition.Key, Field: condition.Field, Op: condition.Op, Value: condition.Value, Actual: truncate(actual, 500), Passed: passed})
		if definition.MatchMode == "any" {
			conditionsPass = conditionsPass || passed
		} else {
			conditionsPass = conditionsPass && passed
		}
	}
	evaluation.Matched = channelMatch && conditionsPass
	if !channelMatch {
		return evaluation
	}
	if conditionsPass {
		evaluation.ShouldRun = true
		evaluation.Branch = "then"
		evaluation.Actions = append([]Action(nil), definition.Actions...)
	} else if len(definition.ElseActions) > 0 {
		evaluation.ShouldRun = true
		evaluation.Branch = "else"
		evaluation.Actions = append([]Action(nil), definition.ElseActions...)
	}
	return evaluation
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
