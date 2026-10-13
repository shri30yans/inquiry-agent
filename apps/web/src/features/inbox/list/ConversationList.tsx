import { Inbox } from "lucide-react";
import { Link } from "react-router";
import { canManage } from "@/features/session/api";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/Button";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { emptyFilters, hasRefinements, type InboxFilters } from "../filters";
import { emptyListTitle } from "../labels";
import { useConversations } from "../queries";
import { ConversationRow } from "./ConversationRow";
import styles from "./ConversationList.module.css";

interface ConversationListProps {
  filters: InboxFilters;
  selectedId: string;
  hrefFor: (id: string) => string;
  onClearFilters: (filters: InboxFilters) => void;
}

/** The API returns at most this many conversations, newest activity first. */
const LIST_LIMIT = 200;

export function ConversationList({ filters, selectedId, hrefFor, onClearFilters }: ConversationListProps) {
  const conversations = useConversations(filters);
  const path = useWorkspacePath();
  const workspace = useWorkspace();

  if (conversations.isPending) return <LoadingState label="Loading conversations" />;
  if (conversations.isError) return <ErrorState error={conversations.error} onRetry={() => void conversations.refetch()} />;

  const rows = conversations.data;
  if (rows.length === 0) return <EmptyList filters={filters} channelsHref={canManage(workspace.role) ? path("settings", "channels") : null} onClear={onClearFilters} />;

  return (
    <>
      <p className="visually-hidden" role="status">
        {rows.length === 1 ? "1 conversation" : `${rows.length} conversations`}
      </p>
      <ul className={styles.list} aria-busy={conversations.isPlaceholderData || undefined}>
        {rows.map((conversation) => (
          <li key={conversation.id}>
            <ConversationRow conversation={conversation} href={hrefFor(conversation.id)} selected={conversation.id === selectedId} />
          </li>
        ))}
      </ul>
      {rows.length >= LIST_LIMIT ? <p className={styles.limit}>Showing the {LIST_LIMIT} most recent. Search or filter to find older conversations.</p> : null}
    </>
  );
}

interface EmptyListProps {
  filters: InboxFilters;
  /** Null when the user cannot connect channels. */
  channelsHref: string | null;
  onClear: (filters: InboxFilters) => void;
}

function EmptyList({ filters, channelsHref, onClear }: EmptyListProps) {
  const refined = hasRefinements(filters);
  if (refined) {
    return (
      <EmptyState
        title={emptyListTitle(filters.status, true)}
        description="Try a different search, or clear the filters to see every conversation in this tab."
        action={
          <Button
            onClick={() => {
              onClear({ ...emptyFilters, status: filters.status });
            }}
          >
            Clear filters
          </Button>
        }
      />
    );
  }
  if (filters.status === "all") {
    return (
      <EmptyState
        icon={<Inbox size={20} aria-hidden />}
        title={emptyListTitle("all", false)}
        description={
          channelsHref
            ? "Messages from your connected email inboxes and WhatsApp numbers appear here."
            : "Messages from your connected email inboxes and WhatsApp numbers appear here. Ask a workspace admin to connect a channel."
        }
        action={channelsHref ? <Link to={channelsHref}>Connect a channel</Link> : undefined}
      />
    );
  }
  return <EmptyState title={emptyListTitle(filters.status, false)} description="Conversations move here when their status changes." />;
}
