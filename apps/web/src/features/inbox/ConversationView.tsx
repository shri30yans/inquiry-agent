import { useId, useState } from "react";
import { Link } from "react-router";
import { ApiError } from "@/shared/api/client";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { DetailsPane } from "./details/DetailsPane";
import { conversationContact } from "./details/contact";
import { useConversation } from "./queries";
import { ThreadPane } from "./thread/ThreadPane";
import styles from "./InboxPage.module.css";

interface ConversationViewProps {
  conversationId: string;
  backHref: string;
}

/** The thread and details columns for the conversation named in the URL. */
export function ConversationView({ conversationId, backHref }: ConversationViewProps) {
  const conversation = useConversation(conversationId);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const detailsId = useId();

  if (conversation.isPending) {
    return (
      <section className={styles.placeholder} aria-label="Conversation">
        <LoadingState label="Opening conversation" />
      </section>
    );
  }
  if (conversation.isError) {
    return (
      <section className={styles.placeholder} aria-label="Conversation">
        {isMissing(conversation.error) ? (
          <EmptyState title="Conversation not found" description="It may have been removed, or the link is for another workspace." action={<Link to={backHref}>Back to all conversations</Link>} />
        ) : (
          <ErrorState error={conversation.error} onRetry={() => void conversation.refetch()} />
        )}
      </section>
    );
  }

  const detail = conversation.data;
  const contact = conversationContact(detail.messages);
  return (
    <>
      <ThreadPane
        key={detail.id}
        conversation={detail}
        title={contact?.name ?? (detail.subject || "Conversation")}
        backHref={backHref}
        detailsId={detailsId}
        detailsOpen={detailsOpen}
        onToggleDetails={() => {
          setDetailsOpen((open) => !open);
        }}
        refreshing={conversation.isFetching}
        onRefresh={() => void conversation.refetch()}
      />
      <DetailsPane
        id={detailsId}
        conversation={detail}
        open={detailsOpen}
        onClose={() => {
          setDetailsOpen(false);
        }}
      />
    </>
  );
}

/** The API answers 404 for an unknown id and 400 for a malformed one; both mean the link is wrong. */
function isMissing(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.status === 400);
}
