import { useId } from "react";
import type { AssistantDraft } from "../api";
import { DraftCard } from "./DraftCard";
import styles from "./DraftSuggestions.module.css";

interface DraftSuggestionsProps {
  drafts: AssistantDraft[];
  activeDraftId: string;
  onUse: (draft: AssistantDraft) => void;
}

/** Assistant drafts awaiting review. Nothing is sent until a teammate sends it from the composer. */
export function DraftSuggestions({ drafts, activeDraftId, onUse }: DraftSuggestionsProps) {
  const headingId = useId();
  if (drafts.length === 0) return null;
  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <h3 id={headingId} className={styles.heading}>
        Suggested replies
      </h3>
      <p className={styles.note}>Drafted by the assistant. Review and edit before sending.</p>
      {drafts.map((draft) => (
        <DraftCard key={draft.id} draft={draft} inUse={draft.id === activeDraftId} onUse={onUse} />
      ))}
    </section>
  );
}
