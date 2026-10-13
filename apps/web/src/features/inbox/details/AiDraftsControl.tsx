import { Button } from "@/shared/ui/Button";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { ConversationDetail } from "../api";
import { useUpdateConversation } from "../queries";
import styles from "./DetailsPane.module.css";

type AiDraftsControlProps = { conversation: Pick<ConversationDetail, "id" | "human_takeover" | "drafts"> };

/** Pauses or resumes assistant drafting for this conversation (human_takeover). */
export function AiDraftsControl({ conversation }: AiDraftsControlProps) {
  const update = useUpdateConversation(conversation.id);
  const toast = useToast();
  const paused = conversation.human_takeover;
  const waiting = conversation.drafts.length;

  function toggle() {
    update.mutate(
      { human_takeover: !paused },
      {
        onSuccess: () => {
          toast.success(paused ? "AI drafts resumed" : "AI drafts paused");
        },
        onError: (error) => {
          toast.error(errorText(error));
        },
      },
    );
  }

  return (
    <>
      <p className={styles.text}>
        {waiting === 0 ? "No suggestions waiting for review." : waiting === 1 ? "1 suggestion waiting for review." : `${waiting} suggestions waiting for review.`}
      </p>
      <p className={styles.muted}>
        {paused
          ? "Paused: the assistant will not draft replies here."
          : "When the reply assistant is on, it drafts replies to new messages in open conversations. Your team reviews every draft."}
      </p>
      <Button size="sm" onClick={toggle} pending={update.isPending}>
        {paused ? "Resume AI drafts" : "Pause AI drafts"}
      </Button>
    </>
  );
}
