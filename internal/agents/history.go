package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const historySelectionPolicy = "current inbound plus retrieved earlier turns ranked by shared terms, then recency; retrieval checks up to 64 recent and 64 full-text matches, skipping earlier messages over 16 KiB"

type historyGroup struct {
	start     int
	end       int
	relevance int
	order     int
}

// selectHistory keeps the complete current inbound message, then fits earlier
// inquiry turns into the same input budget used by the model client. It never
// clips message text; every omission is described in HistoryContext.
func selectHistory(snapshot HistorySnapshot, currentMessageID string, input GenerationInput, budgetTokens int) (GenerationInput, error) {
	history := snapshot.Messages
	if snapshot.TotalMessages < len(history) {
		return GenerationInput{}, errors.New("agents: retrieved history count exceeds eligible history count")
	}
	currentIndex := -1
	for i := range history {
		if history[i].ID == currentMessageID && history[i].Role == "user" {
			currentIndex = i
			break
		}
	}
	if currentIndex < 0 {
		return GenerationInput{}, errors.New("agents: current inbound message is missing from conversation history")
	}

	current := history[currentIndex]
	retrievalOmitted := snapshot.TotalMessages - len(history)
	input.History = []Message{current}
	input.HistoryContext = HistoryContext{
		RelatedMessages:    snapshot.RelatedMessages,
		TotalMessages:      snapshot.TotalMessages,
		RetrievedMessages:  len(history),
		IncludedMessages:   1,
		OmittedMessages:    snapshot.TotalMessages - 1,
		RetrievalTruncated: retrievalOmitted > 0,
		Truncated:          snapshot.TotalMessages > 1,
		Selection:          historySelectionPolicy,
	}
	needed, err := modelInputTokenUpperBound(input)
	if err != nil {
		return GenerationInput{}, fmt.Errorf("agents: estimate required model context: %w", err)
	}
	if needed > budgetTokens {
		return GenerationInput{}, fmt.Errorf("agents: required current inbound and fixed context need up to %d input tokens by the conservative UTF-8 byte bound; configured budget is %d", needed, budgetTokens)
	}

	groups := groupEarlierHistory(history[:currentIndex], current.Content)
	selected := make([]bool, len(groups))
	order := make([]int, len(groups))
	for i := range groups {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := groups[order[i]], groups[order[j]]
		if left.relevance != right.relevance {
			return left.relevance > right.relevance
		}
		return left.order > right.order
	})

	for _, groupIndex := range order {
		selected[groupIndex] = true
		candidate := historyWithSelectedGroups(history[:currentIndex], current, groups, selected)
		input.History = candidate
		input.HistoryContext.IncludedMessages = len(candidate)
		input.HistoryContext.OmittedMessages = snapshot.TotalMessages - len(candidate)
		input.HistoryContext.Truncated = input.HistoryContext.OmittedMessages > 0
		needed, err = modelInputTokenUpperBound(input)
		if err != nil {
			return GenerationInput{}, fmt.Errorf("agents: estimate selected model context: %w", err)
		}
		if needed > budgetTokens {
			selected[groupIndex] = false
		}
	}

	input.History = historyWithSelectedGroups(history[:currentIndex], current, groups, selected)
	input.HistoryContext.IncludedMessages = len(input.History)
	input.HistoryContext.OmittedMessages = snapshot.TotalMessages - len(input.History)
	input.HistoryContext.Truncated = input.HistoryContext.OmittedMessages > 0
	needed, err = modelInputTokenUpperBound(input)
	if err != nil {
		return GenerationInput{}, fmt.Errorf("agents: estimate final model context: %w", err)
	}
	if needed > budgetTokens {
		return GenerationInput{}, fmt.Errorf("agents: selected model context needs up to %d input tokens by the conservative UTF-8 byte bound; configured budget is %d", needed, budgetTokens)
	}
	return input, nil
}

func groupEarlierHistory(history []Message, currentContent string) []historyGroup {
	groups := make([]historyGroup, 0, len(history))
	start := -1
	flush := func(end int) {
		if start < 0 || end <= start {
			return
		}
		group := historyGroup{start: start, end: end, order: start}
		var text strings.Builder
		for i := start; i < end; i++ {
			if history[i].Role == "user" {
				text.WriteString(history[i].Content)
				text.WriteByte(' ')
			}
		}
		group.relevance = sharedTermCount(currentContent, text.String())
		groups = append(groups, group)
	}
	for i, message := range history {
		if message.Role == "user" || (i > 0 && message.ConversationID != history[i-1].ConversationID) {
			flush(i)
			start = i
		} else if start < 0 {
			start = i
		}
	}
	flush(len(history))
	return groups
}

func historyWithSelectedGroups(history []Message, current Message, groups []historyGroup, selected []bool) []Message {
	out := make([]Message, 0, len(history)+1)
	selectedGroups := make(map[int]historyGroup, len(groups))
	for groupIndex, group := range groups {
		if selected[groupIndex] {
			selectedGroups[group.start] = group
		}
	}
	for i := 0; i < len(history); {
		if group, ok := selectedGroups[i]; ok {
			out = append(out, history[group.start:group.end]...)
			i = group.end
			continue
		}
		i++
	}
	out = append(out, current)
	return out
}

func sharedTermCount(current, earlier string) int {
	currentTerms := historyTerms(current)
	earlierTerms := historyTerms(earlier)
	count := 0
	for term := range earlierTerms {
		if _, ok := currentTerms[term]; ok {
			count++
		}
	}
	return count
}

func historyTerms(text string) map[string]struct{} {
	terms := make(map[string]struct{})
	for _, term := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		if utf8.RuneCountInString(term) >= 3 {
			terms[term] = struct{}{}
		}
	}
	return terms
}

func modelInputTokenUpperBound(input GenerationInput) (int, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	return runtime.InputTokenUpperBound(data), nil
}
