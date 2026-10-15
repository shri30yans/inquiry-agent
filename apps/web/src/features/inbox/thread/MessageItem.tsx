import { Sparkles } from "lucide-react";
import { Badge } from "@/shared/ui/Badge";
import { dateTime } from "@/shared/lib/format";
import type { ConversationMessage } from "../api";
import { deliveryLabels, deliveryTones } from "../labels";
import { MessageAttachments } from "./MessageAttachments";
import { messageText } from "./messageText";
import { ReconcileForm } from "./ReconcileForm";
import styles from "./MessageItem.module.css";

function senderName(message: ConversationMessage): string {
  if (message.direction === "outbound") return message.ai_generated ? "Assistant" : "Your team";
  return message.from_name || message.from || "Customer";
}

export function MessageItem({ message }: { message: ConversationMessage }) {
  const text = messageText(message);
  const attachments = message.attachments ?? [];
  return (
    <article className={styles.message} data-direction={message.direction}>
      <header className={styles.meta}>
        <span className={styles.sender}>{senderName(message)}</span>
        <time dateTime={message.sent_at}>{dateTime(message.sent_at)}</time>
        {message.ai_generated ? (
          <Badge tone="info">
            <Sparkles size={12} aria-hidden />
            AI-written
          </Badge>
        ) : null}
      </header>
      <div className={styles.bubble}>
        {message.template_name ? <p className={styles.template}>WhatsApp template · {message.template_name}</p> : null}
        {text ? <p className={styles.body}>{text}</p> : <p className={styles.empty}>No text content</p>}
        {attachments.length ? <MessageAttachments attachments={attachments} /> : null}
      </div>
      {message.delivery_status ? (
        <footer className={styles.delivery}>
          <Badge tone={deliveryTones[message.delivery_status]}>
            {message.channel === "website" && message.delivery_status === "submitted" ? "Available on website" : deliveryLabels[message.delivery_status]}
          </Badge>
        </footer>
      ) : null}
      {message.reconcile_required ? <ReconcileForm messageId={message.id} /> : null}
    </article>
  );
}
