package website

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type websiteRepository struct{}

type websiteChannel struct {
	OrganizationID string
	Settings       []byte
}

type websiteRestoreVisitor struct {
	OrganizationID string
	VisitorID      string
	ConversationID string
	Revoked        bool
	Settings       []byte
}

type websiteSessionRecord struct {
	Scope    WebsiteSessionScope
	Settings []byte
}

type qualificationVisitor struct {
	VisitorID      string
	CaptureStatus  string
	AccountID      string
	ConversationID string
}

type contactRequestRecord struct {
	Status    string
	MessageID string
	Payload   []byte
}

func (websiteRepository) ActiveChannel(ctx context.Context, q db.Querier, accountID string, lock bool) (websiteChannel, error) {
	query := `SELECT a.org_id::text,a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id WHERE a.id=$1::uuid AND a.channel='website' AND a.provider=$2 AND a.status='active' AND o.status='active'`
	if lock {
		query += ` FOR SHARE OF a,o`
	}
	var channel websiteChannel
	err := q.QueryRow(ctx, query, accountID, websiteProvider).Scan(&channel.OrganizationID, &channel.Settings)
	return channel, err
}

func (websiteRepository) InsertConversation(ctx context.Context, q db.Querier, id, orgID, accountID string, at time.Time) (string, error) {
	var conversationID string
	err := q.QueryRow(ctx, `INSERT INTO conversations(id,org_id,account_id,channel,provider_thread_id,subject,status,last_message_at) VALUES($1::uuid,$2::uuid,$3::uuid,'website','website:'||$1::text,'Website inquiry','open',$4) RETURNING id::text`, id, orgID, accountID, at).Scan(&conversationID)
	return conversationID, err
}

func (websiteRepository) InsertVisitor(ctx context.Context, q db.Querier, id, orgID, accountID, conversationID, origin string, resumeHash []byte) error {
	_, err := q.Exec(ctx, `INSERT INTO website_visitors(id,org_id,account_id,conversation_id,origin,resume_hash) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6)`, id, orgID, accountID, conversationID, origin, resumeHash)
	return err
}

func (websiteRepository) InsertSession(ctx context.Context, q db.Querier, id, orgID, accountID, conversationID string, tokenHash []byte, origin string, expiresAt time.Time, visitorID string) error {
	_, err := q.Exec(ctx, `INSERT INTO website_sessions(id,org_id,account_id,conversation_id,token_hash,origin,expires_at,visitor_id) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8::uuid)`, id, orgID, accountID, conversationID, tokenHash, origin, expiresAt, visitorID)
	return err
}

func (websiteRepository) UpdateWidgetOrigin(ctx context.Context, q db.Querier, accountID, origin string, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE channel_accounts SET widget_last_seen_origin=$2,widget_last_seen_at=$3 WHERE id=$1::uuid`, accountID, origin, at)
	return err
}

func (websiteRepository) TouchVisitor(ctx context.Context, q db.Querier, visitorID string) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET last_seen_at=now() WHERE id=$1::uuid AND revoked_at IS NULL`, visitorID)
	return err
}

func (websiteRepository) RestoreVisitor(ctx context.Context, q db.Querier, accountID, origin string, resumeHash []byte) (websiteRestoreVisitor, error) {
	var visitor websiteRestoreVisitor
	err := q.QueryRow(ctx, `SELECT visitor.org_id::text,visitor.id::text,visitor.conversation_id::text,visitor.revoked_at IS NOT NULL,account.settings
		FROM website_visitors visitor JOIN channel_accounts account ON account.id=visitor.account_id AND account.org_id=visitor.org_id
		JOIN organizations org ON org.id=visitor.org_id
		WHERE visitor.account_id=$1::uuid AND visitor.origin=$2 AND visitor.resume_hash=$3
		  AND account.channel='website' AND account.provider=$4 AND account.status='active' AND org.status='active'
		FOR UPDATE OF visitor,account,org`, accountID, origin, resumeHash, websiteProvider).Scan(&visitor.OrganizationID, &visitor.VisitorID, &visitor.ConversationID, &visitor.Revoked, &visitor.Settings)
	return visitor, err
}

func (websiteRepository) DeleteExpiredVisitorSessions(ctx context.Context, q db.Querier, visitorID string) error {
	_, err := q.Exec(ctx, `DELETE FROM website_sessions WHERE visitor_id=$1::uuid AND expires_at<=now()`, visitorID)
	return err
}

func (websiteRepository) UpdateResumeHash(ctx context.Context, q db.Querier, visitorID string, hash []byte) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET resume_hash=$2,last_seen_at=now() WHERE id=$1::uuid`, visitorID, hash)
	return err
}

func (websiteRepository) LockSessionQuota(ctx context.Context, q db.Querier, accountID string) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('website-session-quota:'||$1,0))`, accountID)
	return err
}

func (websiteRepository) DeleteExpiredAccountSessions(ctx context.Context, q db.Querier, accountID string) error {
	_, err := q.Exec(ctx, `DELETE FROM website_sessions WHERE account_id=$1::uuid AND expires_at<=now()`, accountID)
	return err
}

func (websiteRepository) CountActiveSessions(ctx context.Context, q db.Querier, accountID string) (int, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM website_sessions WHERE account_id=$1::uuid AND expires_at>now()`, accountID).Scan(&count)
	return count, err
}

func (websiteRepository) ResolveSession(ctx context.Context, q db.Querier, tokenHash []byte, origin string, lock bool) (websiteSessionRecord, error) {
	query := `SELECT ws.id::text,COALESCE(ws.visitor_id::text,''),ws.org_id::text,ws.account_id::text,ws.conversation_id::text,ws.expires_at,a.settings
		FROM website_sessions ws LEFT JOIN website_visitors visitor ON visitor.id=ws.visitor_id
		JOIN channel_accounts a ON a.id=ws.account_id AND a.org_id=ws.org_id
		JOIN organizations o ON o.id=ws.org_id
		WHERE ws.token_hash=$1 AND ws.origin=$2 AND ws.expires_at>now()
		  AND (ws.visitor_id IS NULL OR visitor.revoked_at IS NULL)
		  AND a.channel='website' AND a.provider=$3 AND a.status='active' AND o.status='active'`
	if lock {
		query += ` FOR UPDATE OF ws`
	}
	var record websiteSessionRecord
	err := q.QueryRow(ctx, query, tokenHash, origin, websiteProvider).Scan(&record.Scope.SessionID, &record.Scope.VisitorID, &record.Scope.OrganizationID, &record.Scope.AccountID, &record.Scope.ConversationID, &record.Scope.ExpiresAt, &record.Settings)
	return record, err
}

func (websiteRepository) LockVisitor(ctx context.Context, q db.Querier, visitorID string) (bool, error) {
	var revoked bool
	err := q.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM website_visitors WHERE id=$1::uuid FOR UPDATE`, visitorID).Scan(&revoked)
	return revoked, err
}

func (websiteRepository) LockActiveChannel(ctx context.Context, q db.Querier, accountID, orgID string) ([]byte, error) {
	var settings []byte
	err := q.QueryRow(ctx, `SELECT a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id
			WHERE a.id=$1::uuid AND a.org_id=$2::uuid AND a.channel='website' AND a.provider=$3
			  AND a.status='active' AND o.status='active' FOR SHARE OF a,o`, accountID, orgID, websiteProvider).Scan(&settings)
	return settings, err
}

func (websiteRepository) RevokeVisitor(ctx context.Context, q db.Querier, visitorID string) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET revoked_at=COALESCE(revoked_at,now()) WHERE id=$1::uuid`, visitorID)
	return err
}

func (websiteRepository) DeleteVisitorSessions(ctx context.Context, q db.Querier, visitorID string) error {
	_, err := q.Exec(ctx, `DELETE FROM website_sessions WHERE visitor_id=$1::uuid`, visitorID)
	return err
}

func (websiteRepository) DeleteSession(ctx context.Context, q db.Querier, sessionID string) error {
	_, err := q.Exec(ctx, `DELETE FROM website_sessions WHERE id=$1::uuid`, sessionID)
	return err
}

func (websiteRepository) RevokeConversationVisitor(ctx context.Context, q db.Querier, orgID, conversationID string) (pgconn.CommandTag, error) {
	return q.Exec(ctx, `UPDATE website_visitors SET revoked_at=COALESCE(revoked_at,now()) WHERE org_id=$1::uuid AND conversation_id=$2::uuid`, orgID, conversationID)
}

func (websiteRepository) DeleteConversationSessions(ctx context.Context, q db.Querier, orgID, conversationID string) error {
	_, err := q.Exec(ctx, `DELETE FROM website_sessions WHERE org_id=$1::uuid AND conversation_id=$2::uuid`, orgID, conversationID)
	return err
}

func (websiteRepository) ReadDiagnostics(ctx context.Context, q db.Querier, orgID, accountID string) (WebsiteDiagnostics, error) {
	var out WebsiteDiagnostics
	err := q.QueryRow(ctx, `SELECT COALESCE(widget_last_seen_origin,''),widget_last_seen_at,widget_origin_rejections FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website'`, accountID, orgID).Scan(&out.LastSeenOrigin, &out.LastSeenAt, &out.OriginRejections)
	return out, err
}

func (websiteRepository) RecordOriginRejection(ctx context.Context, q db.Querier, accountID string) error {
	_, err := q.Exec(ctx, `UPDATE channel_accounts SET widget_origin_rejections=widget_origin_rejections+1 WHERE id=$1::uuid AND channel='website'`, accountID)
	return err
}

func (websiteRepository) LockQualificationVisitor(ctx context.Context, q db.Querier, orgID, conversationID string) (qualificationVisitor, error) {
	var visitor qualificationVisitor
	err := q.QueryRow(ctx, `SELECT v.id::text,v.contact_capture_status,c.account_id::text,c.id::text
			FROM website_visitors v JOIN conversations c ON c.id=v.conversation_id AND c.org_id=v.org_id
			WHERE v.org_id=$1::uuid AND c.id=$2::uuid AND c.channel='website' FOR UPDATE OF v`, orgID, conversationID).Scan(&visitor.VisitorID, &visitor.CaptureStatus, &visitor.AccountID, &visitor.ConversationID)
	return visitor, err
}

func (websiteRepository) HasVerifiedWebsiteIdentity(ctx context.Context, q db.Querier, orgID, conversationID string) (bool, error) {
	var known bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversations c JOIN customer_identities i ON i.org_id=c.org_id AND i.customer_id=c.customer_id AND i.verified_by='verified_by_site' WHERE c.id=$1::uuid AND c.org_id=$2::uuid)`, conversationID, orgID).Scan(&known)
	return known, err
}

func (websiteRepository) StoredContactFieldKeys(ctx context.Context, q db.Querier, orgID, conversationID string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT field_key FROM contact_field_values WHERE org_id=$1::uuid AND contact_id=(SELECT customer_id FROM conversations WHERE id=$2::uuid AND org_id=$1::uuid)
		UNION SELECT jsonb_object_keys(cu.custom_fields) FROM customers cu JOIN conversations c ON c.customer_id=cu.id AND c.org_id=cu.org_id WHERE c.id=$2::uuid AND c.org_id=$1::uuid
		UNION SELECT i.kind FROM customer_identities i JOIN conversations c ON c.customer_id=i.customer_id AND c.org_id=i.org_id WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND i.kind IN ('email','phone')
		UNION SELECT 'name' WHERE EXISTS(SELECT 1 FROM conversations c JOIN customers cu ON cu.id=c.customer_id AND cu.org_id=c.org_id WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND cu.display_name<>'')
		UNION SELECT 'company' WHERE EXISTS(SELECT 1 FROM conversations c JOIN customers cu ON cu.id=c.customer_id AND cu.org_id=c.org_id WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND cu.company<>'')`, orgID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (websiteRepository) ContactCaptureStatus(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (string, error) {
	var status string
	err := q.QueryRow(ctx, `SELECT contact_capture_status FROM website_visitors WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, scope.VisitorID, scope.OrganizationID).Scan(&status)
	return status, err
}

func (websiteRepository) AccountSettings(ctx context.Context, q db.Querier, accountID, orgID string) ([]byte, error) {
	var settings []byte
	err := q.QueryRow(ctx, `SELECT settings FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website'`, accountID, orgID).Scan(&settings)
	return settings, err
}

func (websiteRepository) ContactCaptureFacts(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (knownIdentity, handoff bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversations c JOIN customer_identities i ON i.org_id=c.org_id AND i.customer_id=c.customer_id AND i.verified_by='verified_by_site' WHERE c.id=$1::uuid AND c.org_id=$2::uuid),
		EXISTS(SELECT 1 FROM conversations c WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND c.status='needs_attention' AND c.human_takeover)`, scope.ConversationID, scope.OrganizationID).Scan(&knownIdentity, &handoff)
	return
}

func (websiteRepository) MarkContactRequest(ctx context.Context, q db.Querier, visitorID, messageID string) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET contact_capture_status='requested',contact_capture_message_id=$2::uuid WHERE id=$1::uuid AND contact_capture_status='not_requested'`, visitorID, messageID)
	return err
}

func (websiteRepository) LoadContactRequest(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (contactRequestRecord, error) {
	var record contactRequestRecord
	err := q.QueryRow(ctx, `SELECT v.contact_capture_status,COALESCE(v.contact_capture_message_id::text,''),m.headers
			FROM website_visitors v LEFT JOIN messages m ON m.id=v.contact_capture_message_id
			WHERE v.id=$1::uuid AND v.org_id=$2::uuid FOR UPDATE OF v`, scope.VisitorID, scope.OrganizationID).Scan(&record.Status, &record.MessageID, &record.Payload)
	return record, err
}

func (websiteRepository) RecordContactResponse(ctx context.Context, q db.Querier, visitorID, status string) error {
	_, err := q.Exec(ctx, `UPDATE website_visitors SET contact_capture_status=$2 WHERE id=$1::uuid AND contact_capture_status='requested'`, visitorID, status)
	return err
}

func (websiteRepository) PreChatContactAllowed(ctx context.Context, q db.Querier, scope WebsiteSessionScope) (bool, error) {
	var allowed bool
	err := q.QueryRow(ctx, `SELECT v.contact_capture_status IN ('answered','skipped') OR EXISTS(
		SELECT 1 FROM conversations c JOIN customer_identities i ON i.org_id=c.org_id AND i.customer_id=c.customer_id AND i.verified_by='verified_by_site'
		WHERE c.id=v.conversation_id AND c.org_id=v.org_id)
		FROM website_visitors v WHERE v.id=$1::uuid AND v.org_id=$2::uuid`, scope.VisitorID, scope.OrganizationID).Scan(&allowed)
	return allowed, err
}
