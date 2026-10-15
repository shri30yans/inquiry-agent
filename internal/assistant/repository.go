package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const automaticReplyMaxRunes = 800

const (
	historyRecentCandidateLimit   = 64
	historyRelevantCandidateLimit = 64
	historyEarlierMessageMaxBytes = 16 * 1024
)

// TransactionRunner runs assistant writes in a database transaction.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// PostgresRepository persists assistant drafts and retrieves their source data.
type PostgresRepository struct {
	q  db.Querier
	tx TransactionRunner
}

// NewPostgresRepository constructs the PostgreSQL assistant repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner) (*PostgresRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("assistant: database querier and transaction runner are required")
	}
	return &PostgresRepository{q: q, tx: tx}, nil
}

// Pending returns the newest inbound messages eligible for a suggestion.
func (r *PostgresRepository) Pending(ctx context.Context, limit, maxAttempts int) ([]Candidate, error) {
	rows, err := r.q.Query(ctx, `
		SELECT m.id::text,m.org_id::text,c.id::text,c.channel,c.subject,
		       a.instructions,a.reply_mode,a.handoff_message,
		       m.body_text
		FROM messages m
		JOIN conversations c ON c.id=m.conversation_id
		JOIN organizations tenant ON tenant.id=m.org_id AND tenant.status='active'
		JOIN channel_accounts ca ON ca.id=c.account_id AND ca.org_id=c.org_id
		JOIN assistant_channel_policies a ON a.org_id=m.org_id AND a.channel=c.channel
		WHERE m.direction='inbound' AND c.status='open' AND c.human_takeover=false
		  AND a.reply_mode <> 'off'
		  AND public.inbound_workflows_ready(m.id,m.org_id)
		  AND (c.channel<>'email' OR a.reply_mode<>'safe_auto' OR (
		       m.from_addr IS NOT NULL
		       AND lower(btrim(m.from_addr::text))<>lower(btrim(ca.from_address::text))
		       AND lower(COALESCE(NULLIF(m.headers->>'Auto-Submitted',''),'no'))='no'
		       AND NULLIF(btrim(m.headers->>'List-Id'),'') IS NULL
		       AND lower(split_part(m.from_addr::text,'@',1)) NOT IN ('no-reply','noreply','mailer-daemon','postmaster')
		       AND position(lower(btrim(ca.from_address::text)) in lower(COALESCE(NULLIF(m.headers->>'Reply-To',''),m.from_addr::text)))=0
		  ))
		  AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		            ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		  AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		      AND sent.delivery_status<>'failed' AND (sent.source_message_id=m.id OR
		          (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))
		  AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.source_message_id=m.id)
		  AND NOT EXISTS(SELECT 1 FROM assistant_draft_attempts f WHERE f.source_message_id=m.id
		                 AND (f.attempts >= $2 OR f.next_attempt_at > now() OR f.lease_expires_at>now()))
		ORDER BY m.received_at,m.id LIMIT $1`, limit, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("assistant: query pending messages: %w", err)
	}
	defer rows.Close()

	items := make([]Candidate, 0)
	for rows.Next() {
		var item Candidate
		if err := rows.Scan(&item.MessageID, &item.OrgID, &item.ConversationID, &item.Channel, &item.Subject, &item.Instructions, &item.ReplyMode, &item.HandoffMessage, &item.MessageText); err != nil {
			return nil, fmt.Errorf("assistant: scan pending message: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("assistant: read pending messages: %w", err)
	}
	return items, nil
}

// Claim fences concurrent workers before any paid model request. A crashed
// claim consumes a bounded attempt; only its token may save or record failure.
func (r *PostgresRepository) Claim(ctx context.Context, item Candidate, maxAttempts int) (Candidate, bool, error) {
	token := ids.New()
	var claimed string
	err := r.q.QueryRow(ctx, `INSERT INTO assistant_draft_attempts
		(source_message_id,org_id,attempts,last_error,next_attempt_at,claim_token,lease_expires_at)
		SELECT m.id,m.org_id,1,'',now(),$3::uuid,now()+interval '2 minutes'
		FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id
		JOIN organizations o ON o.id=m.org_id AND o.status='active'
		WHERE m.id=$1::uuid AND m.org_id=$2::uuid AND c.status='open' AND NOT c.human_takeover
		  AND public.inbound_workflows_ready(m.id,m.org_id)
		  AND m.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		            ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		  AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		      AND sent.delivery_status<>'failed' AND (sent.source_message_id=m.id OR
		          (sent.source_message_id IS NULL AND sent.created_at>=m.created_at)))
		  AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.source_message_id=m.id)
		ON CONFLICT(source_message_id) DO UPDATE SET
		  attempts=assistant_draft_attempts.attempts+1,claim_token=EXCLUDED.claim_token,
		  lease_expires_at=EXCLUDED.lease_expires_at,last_error='',updated_at=now()
		WHERE assistant_draft_attempts.org_id=EXCLUDED.org_id
		  AND assistant_draft_attempts.attempts<$4
		  AND assistant_draft_attempts.next_attempt_at<=now()
		  AND (assistant_draft_attempts.lease_expires_at IS NULL OR assistant_draft_attempts.lease_expires_at<=now())
		RETURNING claim_token::text`, item.MessageID, item.OrgID, token, maxAttempts).Scan(&claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, false, nil
	}
	if err != nil {
		return item, false, fmt.Errorf("assistant: generation claim: %w", err)
	}
	item.ClaimToken = claimed
	return item, true, nil
}

// Knowledge searches the published knowledge owned by one organization.
func (r *PostgresRepository) Knowledge(ctx context.Context, orgID, message string) ([]KnowledgeFact, error) {
	terms := makeKnowledgeQuery(message)
	if terms == "" {
		return []KnowledgeFact{}, nil
	}
	rows, err := r.q.Query(ctx, `
		SELECT id::text,version,kind,left(title,160),body,left(source_label,100),left(source_url,400),
		       ts_rank(search_tsv,to_tsquery('simple',$2))::float8
		FROM knowledge_items
		WHERE org_id=$1::uuid AND status='published' AND (expires_at IS NULL OR expires_at>now())
		  AND search_tsv @@ to_tsquery('simple',$2)
		ORDER BY ts_rank(search_tsv,to_tsquery('simple',$2)) DESC,updated_at DESC,id LIMIT 4`, orgID, terms)
	if err != nil {
		return nil, fmt.Errorf("assistant: query approved knowledge: %w", err)
	}
	defer rows.Close()

	facts := make([]KnowledgeFact, 0, 4)
	for rows.Next() {
		var fact KnowledgeFact
		if err := rows.Scan(&fact.ID, &fact.Version, &fact.Kind, &fact.Title, &fact.Body, &fact.SourceLabel, &fact.SourceURL, &fact.Score); err != nil {
			return nil, fmt.Errorf("assistant: scan approved knowledge: %w", err)
		}
		facts = append(facts, fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("assistant: read approved knowledge: %w", err)
	}
	return facts, nil
}

// History returns a bounded candidate pool for context selection. The current
// inbound is always included in full; older messages are drawn from the recent
// 64 and the 64 strongest full-text matches, with a 16 KiB per-message limit.
// TotalMessages counts all eligible messages through the current inbound so
// the service can report every retrieval or model-budget omission. The returned
// body pool is bounded, although PostgreSQL still scans eligible rows for the
// count and full-text ranking, so query CPU remains proportional to history.
func (r *PostgresRepository) History(ctx context.Context, item Candidate) (HistorySnapshot, error) {
	searchQuery := makeHistorySearchQuery(item.MessageText)
	rows, err := r.q.Query(ctx, `
		WITH target AS MATERIALIZED (
			SELECT id,received_at,created_at
			FROM messages
			WHERE id=$2::uuid AND conversation_id=$1::uuid AND direction='inbound'
		), eligible AS NOT MATERIALIZED (
			SELECT m.id,m.direction,m.body_text,m.received_at,m.created_at
			FROM messages m CROSS JOIN target t
			WHERE m.conversation_id=$1::uuid
			  AND (m.direction='inbound' OR m.delivery_status IN ('submitted','accepted_by_provider','delivered','read'))
			  AND (m.received_at,m.created_at,m.id)<=(t.received_at,t.created_at,t.id)
		), prior AS NOT MATERIALIZED (
			SELECT * FROM eligible WHERE id<>$2::uuid
		), recent AS (
			SELECT id,direction,body_text,received_at,created_at
			FROM prior
			WHERE octet_length(body_text)<=$4
			ORDER BY received_at DESC,created_at DESC,id DESC
			LIMIT $5
		), relevant AS (
			SELECT id,direction,body_text,received_at,created_at
			FROM prior
			WHERE $3<>'' AND octet_length(body_text)<=$4
			  AND to_tsvector('simple',body_text) @@ to_tsquery('simple',$3)
			ORDER BY ts_rank(to_tsvector('simple',body_text),to_tsquery('simple',$3)) DESC,
			         received_at DESC,created_at DESC,id DESC
			LIMIT $6
		), current_message AS (
			SELECT m.id,m.direction,m.body_text,m.received_at,m.created_at
			FROM messages m JOIN target t ON t.id=m.id
		), candidates AS (
			SELECT * FROM recent
			UNION SELECT * FROM relevant
			UNION SELECT * FROM current_message
		), total AS (
			SELECT count(*) AS message_count FROM eligible
		)
		SELECT candidates.id::text,candidates.direction,candidates.body_text,total.message_count
		FROM candidates CROSS JOIN total
		ORDER BY candidates.received_at,candidates.created_at,candidates.id`,
		item.ConversationID, item.MessageID, searchQuery, historyEarlierMessageMaxBytes,
		historyRecentCandidateLimit, historyRelevantCandidateLimit)
	if err != nil {
		return HistorySnapshot{}, fmt.Errorf("assistant: query conversation history: %w", err)
	}
	defer rows.Close()

	snapshot := HistorySnapshot{Messages: make([]Message, 0, historyRecentCandidateLimit+historyRelevantCandidateLimit+1)}
	for rows.Next() {
		var id, direction, body string
		if err := rows.Scan(&id, &direction, &body, &snapshot.TotalMessages); err != nil {
			return HistorySnapshot{}, fmt.Errorf("assistant: scan conversation history: %w", err)
		}
		role := "user"
		if direction == "outbound" {
			role = "assistant"
		}
		snapshot.Messages = append(snapshot.Messages, Message{ID: id, Role: role, Content: body})
	}
	if err := rows.Err(); err != nil {
		return HistorySnapshot{}, fmt.Errorf("assistant: read conversation history: %w", err)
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

// SaveDraft writes a suggestion only if its source message and settings remain current.
func (r *PostgresRepository) SaveDraft(ctx context.Context, item Candidate, proposal Suggestion, knowledge []KnowledgeFact) (bool, error) {
	intent, body, autoState, requestID := automaticReplyDisposition(item, proposal, knowledge)
	if knowledge == nil {
		knowledge = []KnowledgeFact{}
	}
	digest := sha256.Sum256([]byte(body))
	contentHash := hex.EncodeToString(digest[:])
	contextJSON, err := json.Marshal(knowledge)
	if err != nil {
		return false, fmt.Errorf("assistant: encode knowledge context: %w", err)
	}
	if proposal.Unanswered == nil {
		proposal.Unanswered = []string{}
	}
	saved := false
	err = r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		// Inbound ingestion locks the conversation before inserting its message.
		// Acquire the same lock in its own statement, then validate in the next
		// statement so READ COMMITTED gets a fresh snapshot after any lock wait.
		var lockedConversation string
		lockErr := tx.QueryRow(ctx, `SELECT c.id::text FROM conversations c
			JOIN assistant_channel_policies a ON a.org_id=c.org_id AND a.channel=c.channel
			WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND c.channel=$3
			FOR UPDATE OF c`, item.OrgID, item.ConversationID, item.Channel).Scan(&lockedConversation)
		if errors.Is(lockErr, pgx.ErrNoRows) {
			return nil
		}
		if lockErr != nil {
			return fmt.Errorf("assistant: lock conversation before saving draft: %w", lockErr)
		}
		// Hold the policy stable through validation and commit. A separate
		// statement after taking the conversation lock observes any policy
		// update that committed while we waited, using the sender's lock order.
		var lockedPolicy string
		policyErr := tx.QueryRow(ctx, `SELECT reply_mode FROM assistant_channel_policies
			WHERE org_id=$1::uuid AND channel=$2 FOR SHARE`, item.OrgID, item.Channel).Scan(&lockedPolicy)
		if errors.Is(policyErr, pgx.ErrNoRows) {
			return nil
		}
		if policyErr != nil {
			return fmt.Errorf("assistant: lock policy before saving draft: %w", policyErr)
		}
		if item.ClaimToken != "" {
			var owned string
			claimErr := tx.QueryRow(ctx, `SELECT claim_token::text FROM assistant_draft_attempts
				WHERE source_message_id=$1::uuid AND org_id=$2::uuid AND claim_token=$3::uuid
				AND lease_expires_at>now() FOR UPDATE`, item.MessageID, item.OrgID, item.ClaimToken).Scan(&owned)
			if errors.Is(claimErr, pgx.ErrNoRows) {
				return nil
			}
			if claimErr != nil {
				return claimErr
			}
		}
		result, execErr := tx.Exec(ctx, `
		WITH valid_context AS MATERIALIZED (
		    SELECT c.id
		    FROM conversations c
			JOIN assistant_channel_policies a ON a.org_id=c.org_id AND a.channel=c.channel
		    WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND c.channel=$3 AND c.status='open' AND c.human_takeover=false
		      AND a.reply_mode=$13
		      AND a.reply_mode <> 'off'
		      AND a.instructions=$14
		      AND a.handoff_message=$15
		      AND public.inbound_workflows_ready($11::uuid,$1::uuid)
		      AND NOT EXISTS(SELECT 1 FROM messages sent WHERE sent.conversation_id=c.id AND sent.direction='outbound'
		          AND sent.delivery_status<>'failed' AND (sent.source_message_id=$11::uuid OR
		              (sent.source_message_id IS NULL AND sent.created_at>=(SELECT created_at FROM messages WHERE id=$11::uuid))))
		      AND EXISTS (
		          SELECT 1 FROM messages source
		          WHERE source.id=$11::uuid AND source.org_id=c.org_id AND source.conversation_id=c.id
		            AND source.direction='inbound'
		            AND source.id=(SELECT latest.id FROM messages latest WHERE latest.conversation_id=c.id AND latest.direction='inbound'
		                          ORDER BY latest.received_at DESC,latest.created_at DESC,latest.id DESC LIMIT 1)
		      )
		)
		INSERT INTO drafts(org_id,conversation_id,channel,status,subject,body_text,recipients,source,category,confidence,
		                   rationale,unanswered_questions,content_hash,source_message_id,knowledge_context,reply_intent,auto_reply_state,auto_request_id,policy_snapshot)
		SELECT $1::uuid,$2::uuid,$3,'proposed',$4,$5,'{}'::jsonb,'agent',NULLIF($6,''),$7,$8,$9::text[],$10,$11::uuid,$12::jsonb,$16,$17,NULLIF($18,'')::uuid,
		       jsonb_build_object('reply_mode',$13::text,'instructions',$14::text,'handoff_message',$15::text)
		FROM valid_context
		ON CONFLICT(source_message_id) WHERE source_message_id IS NOT NULL DO NOTHING`,
			item.OrgID, item.ConversationID, item.Channel, item.Subject, body, proposal.Category,
			proposal.Confidence, proposal.Rationale, proposal.Unanswered, contentHash, item.MessageID, string(contextJSON),
			item.ReplyMode, item.Instructions, item.HandoffMessage, intent, autoState, requestID)
		if execErr != nil {
			return fmt.Errorf("assistant: insert draft: %w", execErr)
		}
		saved = result.RowsAffected() == 1
		if item.ClaimToken != "" {
			_, execErr = tx.Exec(ctx, `UPDATE assistant_draft_attempts SET claim_token=NULL,lease_expires_at=NULL
				WHERE source_message_id=$1::uuid AND claim_token=$2::uuid`, item.MessageID, item.ClaimToken)
			if execErr != nil {
				return execErr
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return saved, nil
}

// automaticReplyDisposition uses the model's constrained action only as a
// candidate signal. Every sendable action also needs deterministic evidence;
// confidence is intentionally not consulted. Unknown model actions remain
// reviewable drafts and can never enter the sender queue.
func automaticReplyDisposition(item Candidate, proposal Suggestion, usedKnowledge []KnowledgeFact) (intent, body, state, requestID string) {
	intent = proposal.ReplyIntent
	if intent != "answer" && intent != "clarification" && intent != "team_followup" {
		intent = "review"
	}
	body = strings.TrimSpace(proposal.Reply)
	if intent == "team_followup" {
		configured := strings.TrimSpace(item.HandoffMessage)
		if configured == "" || utf8.RuneCountInString(configured) > 500 {
			intent = "review"
		} else {
			body = configured
		}
	}
	state = "not_applicable"
	if item.ReplyMode != "safe_auto" {
		return intent, body, state, ""
	}
	state = "skipped"
	short := utf8.RuneCountInString(body) > 0 && utf8.RuneCountInString(body) <= automaticReplyMaxRunes
	eligible := false
	switch intent {
	case "answer":
		eligible = short && hasGroundedAnswer(body, proposal.KnowledgeUsed, usedKnowledge) && hasNoUnanswered(proposal.Unanswered)
	case "clarification":
		eligible = short && asksForOneMissingDetail(body, proposal.Unanswered)
	case "team_followup":
		eligible = body != "" && body == strings.TrimSpace(item.HandoffMessage)
	}
	if eligible {
		state = "queued"
		requestID = ids.New()
	}
	return intent, body, state, requestID
}

func hasRetrievedCitation(citedIDs []string, retrieved []KnowledgeFact) bool {
	if len(citedIDs) == 0 || len(retrieved) == 0 {
		return false
	}
	allowed := make(map[string]struct{}, len(retrieved))
	for _, fact := range retrieved {
		allowed[fact.ID] = struct{}{}
	}
	for _, id := range citedIDs {
		if _, ok := allowed[id]; ok {
			return true
		}
	}
	return false
}

// hasGroundedAnswer permits unattended answers only when the complete reply is
// quoted from one retrieved, approved fact that the model cited. This strict
// check intentionally sends fewer automatic answers than a model confidence
// score or a merely related citation would; paraphrases remain review drafts.
func hasGroundedAnswer(reply string, citedIDs []string, retrieved []KnowledgeFact) bool {
	if !hasRetrievedCitation(citedIDs, retrieved) {
		return false
	}
	cited := make(map[string]struct{}, len(citedIDs))
	for _, id := range citedIDs {
		cited[id] = struct{}{}
	}
	normalizedReply := normalizeEvidenceText(reply)
	if normalizedReply == "" {
		return false
	}
	for _, fact := range retrieved {
		if _, ok := cited[fact.ID]; !ok {
			continue
		}
		if normalizeEvidenceText(fact.Body) == normalizedReply {
			return true
		}
	}
	return false
}

func normalizeEvidenceText(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

func asksForOneMissingDetail(reply string, unanswered []string) bool {
	var missing string
	for _, detail := range unanswered {
		detail = normalizeEvidenceText(detail)
		if detail == "" {
			continue
		}
		if missing != "" {
			return false
		}
		missing = detail
	}
	// The model identifies a candidate field; it cannot invent the unattended
	// question. Keep this small allowlist auditable. All other requests stay in
	// human review, including credentials and payment details.
	question, allowed := approvedClarifications[missing]
	return allowed && normalizeEvidenceText(reply) == normalizeEvidenceText(question)
}

var approvedClarifications = map[string]string{
	"location":     "Which location do you mean?",
	"order number": "What is your order number?",
}

func hasNoUnanswered(questions []string) bool {
	for _, question := range questions {
		if strings.TrimSpace(question) != "" {
			return false
		}
	}
	return true
}

// RecordFailure stores a bounded retry delay for a failed model request.
func (r *PostgresRepository) RecordFailure(ctx context.Context, item Candidate, reason string) error {
	if item.ClaimToken != "" {
		_, err := r.q.Exec(ctx, `UPDATE assistant_draft_attempts SET
			last_error=$4,next_attempt_at=now()+interval '1 minute'*power(5,least(attempts-1,3)),
			claim_token=NULL,lease_expires_at=NULL,updated_at=now()
			WHERE source_message_id=$1::uuid AND org_id=$2::uuid AND claim_token=$3::uuid`,
			item.MessageID, item.OrgID, item.ClaimToken, reason)
		return err
	}
	_, err := r.q.Exec(ctx, `
		INSERT INTO assistant_draft_attempts(source_message_id,org_id,attempts,last_error,next_attempt_at)
		VALUES($1::uuid,$2::uuid,1,$3,now()+interval '1 minute')
		ON CONFLICT(source_message_id) DO UPDATE SET
			attempts=assistant_draft_attempts.attempts+1,
			last_error=EXCLUDED.last_error,
			next_attempt_at=now()+interval '1 minute' * power(5,assistant_draft_attempts.attempts),
			updated_at=now()`, item.MessageID, item.OrgID, reason)
	if err != nil {
		return fmt.Errorf("assistant: record failed attempt: %w", err)
	}
	return nil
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
