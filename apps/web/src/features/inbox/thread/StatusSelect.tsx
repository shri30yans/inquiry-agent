import { useId } from "react";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { ConversationDetail, SettableStatus } from "../api";
import { settableStatuses, statusLabels } from "../labels";
import { useUpdateConversation } from "../queries";
import styles from "./ThreadHeader.module.css";

function isSettable(value: string): value is SettableStatus {
  return settableStatuses.some((status) => status === value);
}

/** Moves the conversation between statuses. Archiving hides it from every tab except Archived. */
export function StatusSelect({ conversation }: { conversation: Pick<ConversationDetail, "id" | "status"> }) {
  const update = useUpdateConversation(conversation.id);
  const toast = useToast();
  const id = useId();

  return (
    <div className={styles.status}>
      <label htmlFor={id} className={styles.statusLabel}>
        Status
      </label>
      <select
        id={id}
        className={styles.statusSelect}
        value={update.isPending && update.variables.status ? update.variables.status : conversation.status}
        disabled={update.isPending}
        onChange={(event) => {
          const status = event.target.value;
          if (!isSettable(status)) return;
          update.mutate(
            { status },
            {
              onSuccess: () => {
                toast.success(`Moved to ${statusLabels[status]}`);
              },
              onError: (error) => {
                toast.error(errorText(error));
              },
            },
          );
        }}
      >
        {isSettable(conversation.status) ? null : (
          <option value={conversation.status} disabled>
            {statusLabels[conversation.status]}
          </option>
        )}
        {settableStatuses.map((status) => (
          <option key={status} value={status}>
            {statusLabels[status]}
          </option>
        ))}
      </select>
    </div>
  );
}
