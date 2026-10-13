import { MessageSquare } from "lucide-react";
import { EmptyState } from "@/shared/ui/States";
import type { ConversationMessage } from "../api";
import { MessageItem } from "./MessageItem";
import styles from "./MessageList.module.css";

export function MessageList({ messages }: { messages: ConversationMessage[] }) {
  if (messages.length === 0) {
    return <EmptyState icon={<MessageSquare size={20} aria-hidden />} title="No messages yet" description="Messages in this conversation appear here." />;
  }
  return (
    <ol className={styles.list} aria-label="Messages">
      {messages.map((message) => (
        <li key={message.id} className={styles.item}>
          <MessageItem message={message} />
        </li>
      ))}
    </ol>
  );
}
