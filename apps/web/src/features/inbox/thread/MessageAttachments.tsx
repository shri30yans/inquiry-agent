import { Download, Paperclip } from "lucide-react";
import { useWorkspace } from "@/features/session/workspace";
import { formatBytes } from "@/shared/lib/format";
import { attachmentUrl, type ConversationAttachment } from "../api";
import styles from "./MessageAttachments.module.css";

const unavailableLabels: Record<Exclude<ConversationAttachment["status"], "stored">, string> = {
  staged: "Not sent",
  sending: "Sending",
  failed: "Could not be stored",
  too_large: "Too large to store",
};

/** Files on a message. Stored files download through the API; others explain why they cannot. */
export function MessageAttachments({ attachments }: { attachments: ConversationAttachment[] }) {
  const { id: workspaceId } = useWorkspace();
  return (
    <ul className={styles.list} aria-label="Attachments">
      {attachments.map((attachment) => (
        <li key={attachment.id} className={styles.item}>
          {attachment.status === "stored" ? (
            <a className={styles.link} href={attachmentUrl(workspaceId, attachment.id)} download={attachment.filename}>
              <Download size={14} aria-hidden />
              <span className={styles.name}>{attachment.filename}</span>
              <span className={styles.size}>{formatBytes(attachment.size_bytes)}</span>
            </a>
          ) : (
            <span className={styles.unavailable}>
              <Paperclip size={14} aria-hidden />
              <span className={styles.name}>{attachment.filename}</span>
              <span className={styles.size}>{unavailableLabels[attachment.status]}</span>
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}
