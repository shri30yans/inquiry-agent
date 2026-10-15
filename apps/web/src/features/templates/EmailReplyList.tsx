import { Pencil, Trash2 } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import type { EmailReplyTemplate } from "./api";
import styles from "./TemplateList.module.css";

interface EmailReplyListProps {
  replies: EmailReplyTemplate[];
  /** Omitted for people who cannot manage templates. */
  onEdit: ((reply: EmailReplyTemplate) => void) | undefined;
  /** Omitted for people who cannot delete. */
  onDelete: ((reply: EmailReplyTemplate) => void) | undefined;
}

export function EmailReplyList({ replies, onEdit, onDelete }: EmailReplyListProps) {
  return (
    <ul className={styles.list}>
      {replies.map((reply) => (
        <li key={reply.id} className={styles.row}>
          <div className={styles.copy}>
            <strong className={styles.title}>{reply.label}</strong>
            <span className={styles.meta}>{reply.subject || "No subject"}</span>
            <p className={styles.preview}>{reply.body_text}</p>
          </div>
          {onEdit || onDelete ? (
            <div className={styles.actions}>
              {onEdit ? (
                <Button size="sm" variant="ghost" icon={<Pencil size={14} aria-hidden />} aria-label={`Edit ${reply.label}`} onClick={() => { onEdit(reply); }}>
                  Edit
                </Button>
              ) : null}
              {onDelete ? (
                <Button size="sm" variant="ghost" icon={<Trash2 size={14} aria-hidden />} aria-label={`Delete ${reply.label}`} onClick={() => { onDelete(reply); }}>
                  Delete
                </Button>
              ) : null}
            </div>
          ) : null}
        </li>
      ))}
    </ul>
  );
}
