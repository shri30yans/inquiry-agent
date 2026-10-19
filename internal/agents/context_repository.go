package agents

import (
	"context"
	"fmt"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func (r *PostgresRepository) Knowledge(ctx context.Context, orgID, message string) ([]runtime.KnowledgeFact, error) {
	terms := makeKnowledgeQuery(message)
	if terms == "" {
		return []runtime.KnowledgeFact{}, nil
	}
	rows, err := r.q.Query(ctx, `
		SELECT id::text,version,kind,left(title,160),body,left(source_label,100),left(source_url,400),
		       ts_rank(search_tsv,to_tsquery('simple',$2))::float8
		FROM knowledge_items
		WHERE org_id=$1::uuid AND status='published' AND (expires_at IS NULL OR expires_at>now())
		  AND search_tsv @@ to_tsquery('simple',$2)
		ORDER BY ts_rank(search_tsv,to_tsquery('simple',$2)) DESC,updated_at DESC,id LIMIT 4`, orgID, terms)
	if err != nil {
		return nil, fmt.Errorf("agents: query approved knowledge: %w", err)
	}
	defer rows.Close()

	facts := make([]runtime.KnowledgeFact, 0, 4)
	for rows.Next() {
		var fact runtime.KnowledgeFact
		if err := rows.Scan(&fact.ID, &fact.Version, &fact.Kind, &fact.Title, &fact.Body, &fact.SourceLabel, &fact.SourceURL, &fact.Score); err != nil {
			return nil, fmt.Errorf("agents: scan approved knowledge: %w", err)
		}
		facts = append(facts, fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agents: read approved knowledge: %w", err)
	}
	return facts, nil
}

// History selects tenant-scoped turns from the current thread and other threads
// explicitly linked to the same customer. Channel/thread provenance stays on
// every turn; a shared display name or an unlinked identity is never a join key.
// The current inbound remains complete and last; omitted context is counted.
func (r *PostgresRepository) History(ctx context.Context, item runtime.Candidate) (HistorySnapshot, error) {
	searchQuery := makeHistorySearchQuery(item.MessageText)
	rows, err := r.q.Query(ctx, `
        WITH target AS MATERIALIZED (
            SELECT m.id,m.received_at,m.created_at,m.sent_at,c.customer_id
            FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
            WHERE m.id=$2::uuid AND m.conversation_id=$1::uuid AND m.org_id=$7::uuid AND m.direction='inbound'
        ), eligible AS NOT MATERIALIZED (
            SELECT m.id,m.direction,m.body_text,m.received_at,m.created_at,m.conversation_id,m.channel,m.sent_at
            FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id CROSS JOIN target t
            WHERE m.org_id=$7::uuid
              AND (m.conversation_id=$1::uuid OR (t.customer_id IS NOT NULL AND c.customer_id=t.customer_id))
              AND (m.direction='inbound' OR m.delivery_status IN ('submitted','accepted_by_provider','delivered','read'))
              AND (m.received_at,m.created_at,m.id)<=(t.received_at,t.created_at,t.id)
              AND (m.conversation_id=$1::uuid OR m.sent_at<=t.sent_at)
        ), prior AS NOT MATERIALIZED (
            SELECT * FROM eligible WHERE id<>$2::uuid
        ), recent AS (
            SELECT * FROM prior WHERE octet_length(body_text)<=$4
            ORDER BY sent_at DESC,received_at DESC,created_at DESC,id DESC LIMIT $5
        ), relevant AS (
            SELECT * FROM prior WHERE $3<>'' AND octet_length(body_text)<=$4
              AND to_tsvector('simple',body_text) @@ to_tsquery('simple',$3)
            ORDER BY ts_rank(to_tsvector('simple',body_text),to_tsquery('simple',$3)) DESC,
                sent_at DESC,received_at DESC,created_at DESC,id DESC LIMIT $6
        ), candidates AS (
            SELECT * FROM recent UNION SELECT * FROM relevant UNION SELECT * FROM eligible WHERE id=$2::uuid
        ), total AS (
            SELECT count(*) AS message_count,count(*) FILTER(WHERE conversation_id<>$1::uuid) AS related_count FROM eligible
        )
        SELECT c.id::text,c.direction,c.body_text,c.conversation_id::text,c.channel,c.sent_at,total.message_count,total.related_count
        FROM candidates c CROSS JOIN total
        ORDER BY (c.id=$2::uuid),c.sent_at,c.received_at,c.created_at,c.id`,
		item.ConversationID, item.MessageID, searchQuery, historyEarlierMessageMaxBytes,
		historyRecentCandidateLimit, historyRelevantCandidateLimit, item.OrgID)
	if err != nil {
		return HistorySnapshot{}, fmt.Errorf("agents: query customer conversation history: %w", err)
	}
	defer rows.Close()
	snapshot := HistorySnapshot{Messages: make([]Message, 0, historyRecentCandidateLimit+historyRelevantCandidateLimit+1)}
	for rows.Next() {
		var message Message
		var direction string
		var at time.Time
		if err := rows.Scan(&message.ID, &direction, &message.Content, &message.ConversationID, &message.Channel, &at, &snapshot.TotalMessages, &snapshot.RelatedMessages); err != nil {
			return HistorySnapshot{}, fmt.Errorf("agents: scan customer history: %w", err)
		}
		message.Role = "user"
		if direction == "outbound" {
			message.Role = "assistant"
		}
		message.SentAt = at.UTC().Format(time.RFC3339Nano)
		snapshot.Messages = append(snapshot.Messages, message)
	}
	if err := rows.Err(); err != nil {
		return HistorySnapshot{}, fmt.Errorf("agents: read customer history: %w", err)
	}
	return snapshot, nil
}

func makeHistorySearchQuery(text string) string {
	stopWords := map[string]bool{
		"the": true, "and": true, "for": true, "with": true, "what": true,
		"when": true, "where": true, "how": true, "does": true, "have": true,
		"from": true, "about": true, "you": true, "your": true, "our": true,
		"are": true, "can": true, "will": true, "who": true, "why": true,
		"this": true, "that": true,
	}
	seen := make(map[string]struct{})
	terms := make([]string, 0, 24)
	for _, term := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		if utf8.RuneCountInString(term) < 3 || stopWords[term] {
			continue
		}
		if _, ok := seen[term]; ok {
			continue
		}
		seen[term] = struct{}{}
		terms = append(terms, term)
		if len(terms) == cap(terms) {
			break
		}
	}
	return strings.Join(terms, " | ")
}

func makeKnowledgeQuery(text string) string {
	stopWords := map[string]bool{"the": true, "and": true, "for": true, "with": true, "what": true, "when": true, "where": true, "how": true, "does": true, "have": true, "from": true, "about": true, "you": true, "your": true, "our": true, "are": true, "can": true, "will": true, "who": true, "why": true, "this": true, "that": true}
	if len(text) > 12000 {
		text = strings.ToValidUTF8(text[:12000], "")
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	seen := make(map[string]struct{})
	terms := make([]string, 0, 12)
	for _, word := range words {
		if len([]rune(word)) < 2 || stopWords[word] {
			continue
		}
		if _, ok := seen[word]; ok {
			continue
		}
		seen[word] = struct{}{}
		terms = append(terms, word)
		if len(terms) == 12 {
			break
		}
	}
	return strings.Join(terms, " | ")
}
