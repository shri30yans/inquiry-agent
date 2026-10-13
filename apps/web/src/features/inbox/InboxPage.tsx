import { useRef } from "react";
import { MessagesSquare } from "lucide-react";
import { Page } from "@/shared/ui/Page";
import { EmptyState } from "@/shared/ui/States";
import { ConversationView } from "./ConversationView";
import { ListPane } from "./list/ListPane";
import { useInboxRoute } from "./useInboxRoute";
import { useSearchShortcut } from "./useSearchShortcut";
import styles from "./InboxPage.module.css";

/**
 * Three panes that fill the viewport: the filtered conversation list, the
 * selected thread with its composer, and the conversation's details.
 */
export function InboxPage() {
  const { conversationId, filters, setFilters, conversationHref } = useInboxRoute();
  const searchRef = useRef<HTMLInputElement>(null);
  useSearchShortcut(searchRef);

  return (
    <Page title="Inbox" layout="full">
      <div className={styles.layout} data-selected={conversationId ? true : undefined}>
        <ListPane filters={filters} selectedId={conversationId} hrefFor={conversationHref} onFiltersChange={setFilters} searchRef={searchRef} />
        {conversationId ? (
          <ConversationView key={conversationId} conversationId={conversationId} backHref={conversationHref("")} />
        ) : (
          <section className={styles.placeholder} aria-label="Conversation">
            <EmptyState
              icon={<MessagesSquare size={20} aria-hidden />}
              title="Select a conversation"
              description="Choose a conversation from the list to read the thread and reply."
            />
          </section>
        )}
      </div>
    </Page>
  );
}
