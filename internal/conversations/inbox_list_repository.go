package conversations

import (
	"context"
	"fmt"
)

func (r *PostgresInboxRepository) List(ctx context.Context, org, user string, filter ListFilter, limit int) (Page, error) {
	status, archived := filter.Status, filter.Status == "archived"
	if status == "all" || archived {
		status = ""
	}
	rows, err := r.q.Query(ctx, `
SELECT c.id::text,c.channel,c.subject,c.status,c.unread_count,c.last_message_at,
       COALESCE(m.body_text,''),COALESCE(contact.from_name,''),COALESCE(contact.from_addr::text,contact.to_addrs[1]::text,''),
       c.assignee_user_id::text,COALESCE(NULLIF(assignee.display_name,''),assignee.email::text,''),c.priority,readstate.unread,reopened.is_reopened
FROM conversations c
LEFT JOIN users assignee ON assignee.id=c.assignee_user_id
LEFT JOIN customers customer ON customer.id=c.customer_id AND customer.org_id=c.org_id
LEFT JOIN LATERAL (SELECT body_text FROM messages WHERE org_id=c.org_id AND conversation_id=c.id ORDER BY sent_at DESC LIMIT 1) m ON true
LEFT JOIN LATERAL (SELECT from_name,from_addr,to_addrs FROM messages WHERE org_id=c.org_id AND conversation_id=c.id AND direction='inbound' ORDER BY sent_at LIMIT 1) contact ON true
LEFT JOIN conversation_read_states receipt ON receipt.org_id=c.org_id AND receipt.conversation_id=c.id AND receipt.user_id=$9::uuid
LEFT JOIN LATERAL (SELECT EXISTS(SELECT 1 FROM messages inbound WHERE inbound.org_id=c.org_id AND inbound.conversation_id=c.id AND inbound.direction='inbound' AND inbound.created_at>COALESCE(receipt.last_read_at,'-infinity'::timestamptz)) OR EXISTS(SELECT 1 FROM conversation_notes n WHERE n.org_id=c.org_id AND n.conversation_id=c.id AND n.author_user_id<>$9::uuid AND n.created_at>COALESCE(receipt.last_read_at,'-infinity'::timestamptz)) AS unread) readstate ON true
LEFT JOIN LATERAL (SELECT EXISTS(SELECT 1 FROM conversation_activity_events reopened_event WHERE reopened_event.org_id=c.org_id AND reopened_event.conversation_id=c.id AND reopened_event.kind='reopened' AND reopened_event.created_at>COALESCE((SELECT max(done.created_at) FROM conversation_activity_events done WHERE done.org_id=c.org_id AND done.conversation_id=c.id AND done.kind IN ('teammate_replied','resolved')),'-infinity'::timestamptz)) AS is_reopened) reopened ON true
LEFT JOIN conversations cursor ON cursor.id=NULLIF($12,'')::uuid AND cursor.org_id=c.org_id
WHERE c.org_id=$1::uuid AND (c.status='archived')=$2 AND ($3='' OR c.status=$3) AND ($4='' OR c.channel=$4)
  AND ($5='' OR ($5='unassigned' AND c.assignee_user_id IS NULL) OR c.assignee_user_id=CASE WHEN $5 IN ('','unassigned') THEN NULL ELSE $5::uuid END)
  AND (NOT $6 OR readstate.unread)
  AND ($7='' OR EXISTS(SELECT 1 FROM unnest(customer.tags) AS tag(value) WHERE value ILIKE $7))
  AND ($8='' OR c.subject ILIKE '%'||$8||'%' OR contact.from_name ILIKE '%'||$8||'%' OR contact.from_addr::text ILIKE '%'||$8||'%' OR EXISTS(SELECT 1 FROM messages sm WHERE sm.org_id=c.org_id AND sm.conversation_id=c.id AND sm.body_text ILIKE '%'||$8||'%') OR EXISTS(SELECT 1 FROM customer_identities ci WHERE ci.org_id=c.org_id AND ci.customer_id=c.customer_id AND ci.value ILIKE '%'||$8||'%'))
  AND ($10='' OR c.priority=$10)
  AND ($12='' OR cursor.id IS NOT NULL AND ((($11='priority') AND ((CASE c.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END)<(CASE cursor.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END) OR (CASE c.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END)=(CASE cursor.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END) AND (COALESCE(c.last_message_at,'-infinity'::timestamptz),c.id)<(COALESCE(cursor.last_message_at,'-infinity'::timestamptz),cursor.id))) OR ($11<>'priority' AND (COALESCE(c.last_message_at,'-infinity'::timestamptz),c.id)<(COALESCE(cursor.last_message_at,'-infinity'::timestamptz),cursor.id))))
ORDER BY CASE WHEN $11='priority' THEN CASE c.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'normal' THEN 2 ELSE 1 END ELSE 0 END DESC,c.last_message_at DESC NULLS LAST,c.id DESC
LIMIT $13`, org, archived, status, filter.Channel, filter.Assignee, filter.UnreadOnly, filter.Tag, filter.Search, user, filter.Priority, filter.Sort, filter.Cursor, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("conversations: list inbox: %w", err)
	}
	defer rows.Close()
	page := Page{Items: make([]Summary, 0, limit)}
	for rows.Next() {
		var item Summary
		if err := rows.Scan(&item.ID, &item.Channel, &item.Subject, &item.Status, &item.UnreadCount, &item.LastMessageAt, &item.Preview, &item.ContactName, &item.ContactAddress, &item.AssigneeUserID, &item.AssigneeName, &item.Priority, &item.Unread, &item.Reopened); err != nil {
			return Page{}, fmt.Errorf("conversations: scan inbox row: %w", err)
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("conversations: read inbox rows: %w", err)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = page.Items[len(page.Items)-1].ID
	}
	return page, nil
}
