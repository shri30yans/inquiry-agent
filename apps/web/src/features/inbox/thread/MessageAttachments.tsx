import { useState } from "react";
import { Download, Paperclip } from "lucide-react";
import { useWorkspace } from "@/features/session/workspace";
import { formatBytes } from "@/shared/lib/format";
import { downloadAttachment, type ConversationAttachment } from "../api";
import styles from "./MessageAttachments.module.css";

const unavailableLabels: Record<Exclude<ConversationAttachment["status"], "stored">, string> = {
  staged: "Not sent",
  sending: "Sending",
  failed: "Could not be stored",
  too_large: "Too large to store",
};

/** Files on a message. Stored files download through the authenticated API. */
export function MessageAttachments({ attachments }: { attachments: ConversationAttachment[] }) {
  const { id: workspaceId } = useWorkspace();
  return (
    <ul className={styles.list} aria-label="Attachments">
      {attachments.map((attachment) => attachment.status === "stored" ? (
        <StoredAttachment key={attachment.id} attachment={attachment} workspaceId={workspaceId} />
      ) : (
        <li key={attachment.id} className={styles.item}>
          <span className={styles.unavailable}>
            <Paperclip size={14} aria-hidden />
            <span className={styles.name}>{attachment.filename}</span>
            <span className={styles.size}>{unavailableLabels[attachment.status]}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

function StoredAttachment({ attachment, workspaceId }: { attachment: ConversationAttachment; workspaceId: string }) {
  const [isDownloading, setIsDownloading] = useState(false);
  const [failed, setFailed] = useState(false);

  async function download() {
    if (isDownloading) return;
    setFailed(false);
    setIsDownloading(true);
    try {
      const blob = await downloadAttachment(workspaceId, attachment.id);
      saveBlob(blob, attachment.filename);
    } catch {
      setFailed(true);
    } finally {
      setIsDownloading(false);
    }
  }

  return (
    <li className={styles.item}>
      <button className={styles.link} type="button" onClick={() => void download()} disabled={isDownloading} aria-busy={isDownloading}>
        <Download size={14} aria-hidden />
        <span className={styles.name}>{attachment.filename}</span>
        <span className={styles.size}>{isDownloading ? "Downloading…" : formatBytes(attachment.size_bytes)}</span>
      </button>
      {failed ? <span className={styles.error} role="alert">Could not download this file. Try again.</span> : null}
    </li>
  );
}

function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.hidden = true;
  document.body.append(link);
  try {
    link.click();
  } finally {
    link.remove();
    window.setTimeout(() => {
      URL.revokeObjectURL(url);
    }, 0);
  }
}
