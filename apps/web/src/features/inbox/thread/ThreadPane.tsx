import { useEffect, useReducer, useRef, useState } from "react";
import type { AssistantDraft, ConversationDetail, DeliveryResponse } from "../api";
import { Composer } from "../composer/Composer";
import { composerReducer, emptyComposer } from "../composer/composerState";
import { DeliveryNotice } from "./DeliveryNotice";
import { DraftSuggestions } from "./DraftSuggestions";
import { MessageList } from "./MessageList";
import { ThreadHeader } from "./ThreadHeader";
import styles from "./ThreadPane.module.css";

interface ThreadPaneProps {
  conversation: ConversationDetail;
  title: string;
  backHref: string;
  detailsId: string;
  detailsOpen: boolean;
  onToggleDetails: () => void;
  refreshing: boolean;
  onRefresh: () => void;
}

/**
 * The middle column: messages, assistant drafts and the composer. Mount one
 * per conversation (keyed by id) so a half-written reply never carries over.
 */
export function ThreadPane({ conversation, ...header }: ThreadPaneProps) {
  const [composer, dispatch] = useReducer(composerReducer, emptyComposer);
  const [notice, setNotice] = useState<DeliveryResponse | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const lastMessageId = conversation.messages.at(-1)?.id;

  useEffect(() => {
    const scroller = scrollRef.current;
    if (scroller) scroller.scrollTop = scroller.scrollHeight;
  }, [lastMessageId]);

  function loadDraft(draft: AssistantDraft) {
    dispatch({ type: "useDraft", draft });
  }

  return (
    <section className={styles.thread} aria-label="Conversation">
      <ThreadHeader conversation={conversation} {...header} />
      <div ref={scrollRef} className={styles.scroll}>
        <MessageList messages={conversation.messages} />
        <DraftSuggestions drafts={conversation.drafts} activeDraftId={composer.draftId} onUse={loadDraft} />
      </div>
      {notice ? (
        <DeliveryNotice
          response={notice}
          onDismiss={() => {
            setNotice(null);
          }}
        />
      ) : null}
      <Composer conversation={conversation} state={composer} dispatch={dispatch} onWarning={setNotice} />
    </section>
  );
}
