package conversations

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type noteRepository struct{ q db.Querier }

type noteIdentity struct {
	OrganizationID string
	ConversationID string
	AuthorID       string
	RequestID      string
	Body           string
}

type notePageQuery struct {
	OrganizationID string
	ConversationID string
	CursorID       string
	CursorAt       time.Time
	Limit          int
}

func (r noteRepository) lockAuthor(ctx context.Context, tx db.Querier, org, author string) error {
	var member string
	return tx.QueryRow(ctx, `SELECT m.user_id::text FROM organization_memberships m JOIN users u ON u.id=m.user_id JOIN organizations o ON o.id=m.org_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active' AND o.status='active' FOR SHARE OF m,u,o`, org, author).Scan(&member)
}

func (r noteRepository) lockConversation(ctx context.Context, tx db.Querier, org, conversation string) error {
	var found string
	return tx.QueryRow(ctx, `SELECT id::text FROM conversations WHERE org_id=$1::uuid AND id=$2::uuid FOR KEY SHARE`, org, conversation).Scan(&found)
}

func (r noteRepository) createOrFind(ctx context.Context, tx db.Querier, in noteIdentity) (ConversationNote, bool, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO conversation_notes(org_id,conversation_id,author_user_id,client_request_id,body) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5) ON CONFLICT ON CONSTRAINT conversation_notes_request_key DO NOTHING RETURNING id::text`, in.OrganizationID, in.ConversationID, in.AuthorID, in.RequestID, in.Body).Scan(&id)
	created := err == nil
	if err != nil && err != pgx.ErrNoRows {
		return ConversationNote{}, false, err
	}
	var note ConversationNote
	err = tx.QueryRow(ctx, `SELECT n.id::text,n.author_user_id::text,COALESCE(NULLIF(u.display_name,''),'Teammate'),n.body,n.created_at FROM conversation_notes n JOIN users u ON u.id=n.author_user_id WHERE n.org_id=$1::uuid AND n.conversation_id=$2::uuid AND n.author_user_id=$3::uuid AND n.client_request_id=$4::uuid`, in.OrganizationID, in.ConversationID, in.AuthorID, in.RequestID).Scan(&note.ID, &note.AuthorUserID, &note.AuthorName, &note.Body, &note.CreatedAt)
	return note, created, err
}

func (r noteRepository) mentionedUsers(ctx context.Context, tx db.Querier, org, note string) ([]string, error) {
	var users []string
	err := tx.QueryRow(ctx, `SELECT COALESCE(array_agg(mentioned_user_id::text ORDER BY mentioned_user_id),ARRAY[]::text[]) FROM conversation_note_mentions WHERE org_id=$1::uuid AND note_id=$2::uuid`, org, note).Scan(&users)
	return users, err
}

func (r noteRepository) activeMember(ctx context.Context, tx db.Querier, org, user string) (bool, error) {
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active' FOR SHARE OF m,u)`, org, user).Scan(&active)
	return active, err
}

func (r noteRepository) addMention(ctx context.Context, tx db.Querier, org, note, conversation, user string) error {
	_, err := tx.Exec(ctx, `INSERT INTO conversation_note_mentions(org_id,note_id,conversation_id,mentioned_user_id) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid) ON CONFLICT DO NOTHING`, org, note, conversation, user)
	return err
}

func (r noteRepository) notifyMention(ctx context.Context, tx db.Querier, org, note, conversation, user string) error {
	_, err := tx.Exec(ctx, `INSERT INTO notifications(org_id,user_id,conversation_id,notification_key,title,body) SELECT $1::uuid,$4::uuid,$3::uuid,'note_mention:'||$2::text||':'||$4::text,'You were mentioned in a team note',left(COALESCE(NULLIF(trim(c.subject),''),'Conversation')||' has a new team note.',1000) FROM conversations c WHERE c.org_id=$1::uuid AND c.id=$3::uuid ON CONFLICT(org_id,user_id,notification_key) DO NOTHING`, org, note, conversation, user)
	return err
}

func (r noteRepository) conversationExists(ctx context.Context, org, conversation string) (bool, error) {
	var found bool
	err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversations WHERE org_id=$1::uuid AND id=$2::uuid)`, org, conversation).Scan(&found)
	return found, err
}

func (r noteRepository) list(ctx context.Context, in notePageQuery) ([]ConversationNote, error) {
	rows, err := r.q.Query(ctx, `SELECT n.id::text,n.author_user_id::text,COALESCE(NULLIF(u.display_name,''),'Teammate'),n.body,n.created_at,COALESCE((SELECT array_agg(m.mentioned_user_id::text ORDER BY m.mentioned_user_id) FROM conversation_note_mentions m WHERE m.org_id=n.org_id AND m.note_id=n.id),ARRAY[]::text[]) FROM conversation_notes n JOIN users u ON u.id=n.author_user_id WHERE n.org_id=$1::uuid AND n.conversation_id=$2::uuid AND ($3='' OR (n.created_at,n.id)<($4::timestamptz,NULLIF($3,'')::uuid)) ORDER BY n.created_at DESC,n.id DESC LIMIT $5`, in.OrganizationID, in.ConversationID, in.CursorID, in.CursorAt, in.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ConversationNote, 0, in.Limit)
	for rows.Next() {
		var note ConversationNote
		if err := rows.Scan(&note.ID, &note.AuthorUserID, &note.AuthorName, &note.Body, &note.CreatedAt, &note.MentionedUserIDs); err != nil {
			return nil, err
		}
		items = append(items, note)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
