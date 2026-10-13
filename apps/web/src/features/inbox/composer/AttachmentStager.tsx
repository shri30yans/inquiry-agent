import { useId, useState, type ChangeEvent, type Dispatch } from "react";
import { Paperclip, X } from "lucide-react";
import { ApiError } from "@/shared/api/client";
import { formatBytes } from "@/shared/lib/format";
import { IconButton } from "@/shared/ui/Button";
import { errorText } from "@/shared/ui/States";
import { useUploadAttachment } from "../queries";
import type { ComposerAction } from "./composerState";
import type { StagedAttachment } from "../api";
import styles from "./AttachmentStager.module.css";

/** The email adapter's per-message cap (internal/integrations/email DefaultLimits). */
const MAX_ATTACHMENTS = 50;

interface AttachmentStagerProps {
  conversationId: string;
  attachments: StagedAttachment[];
  dispatch: Dispatch<ComposerAction>;
}

function uploadError(file: File, error: unknown): string {
  if (error instanceof ApiError && error.status === 413) return `${file.name} is larger than the attachment size limit.`;
  return `${file.name}: ${errorText(error)}`;
}

/**
 * Uploads files one at a time and stages them for the reply. Staged files are
 * only sent with the reply; removing one here leaves it unsent.
 */
export function AttachmentStager({ conversationId, attachments, dispatch }: AttachmentStagerProps) {
  const upload = useUploadAttachment(conversationId);
  const inputId = useId();
  const [uploading, setUploading] = useState<string[]>([]);
  const [errors, setErrors] = useState<string[]>([]);

  async function stage(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files ?? []);
    event.target.value = "";
    setErrors([]);
    for (const file of files) {
      setUploading((current) => [...current, file.name]);
      try {
        dispatch({ type: "addAttachment", attachment: await upload.mutateAsync(file) });
      } catch (error) {
        setErrors((current) => [...current, uploadError(file, error)]);
      } finally {
        setUploading((current) => current.filter((name) => name !== file.name));
      }
    }
  }

  const full = attachments.length >= MAX_ATTACHMENTS;
  return (
    <div className={styles.stager}>
      <div className={styles.row}>
        <label htmlFor={inputId} className={styles.pick} aria-disabled={full || undefined}>
          <Paperclip size={15} aria-hidden />
          Attach files
        </label>
        <input id={inputId} className="visually-hidden" type="file" multiple disabled={full} onChange={(event) => void stage(event)} />
        {uploading.length ? (
          <span className={styles.status} role="status">
            Uploading {uploading.join(", ")}…
          </span>
        ) : null}
      </div>
      {attachments.length ? (
        <ul className={styles.list} aria-label="Attached files">
          {attachments.map((attachment) => (
            <li key={attachment.id} className={styles.item}>
              <span className={styles.name}>{attachment.filename}</span>
              <span className={styles.size}>{formatBytes(attachment.size_bytes)}</span>
              <IconButton
                label={`Remove ${attachment.filename}`}
                onClick={() => {
                  dispatch({ type: "removeAttachment", id: attachment.id });
                }}
              >
                <X size={14} aria-hidden />
              </IconButton>
            </li>
          ))}
        </ul>
      ) : null}
      {errors.length ? (
        <ul className={styles.errors} role="alert">
          {errors.map((message) => (
            <li key={message}>{message}</li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
