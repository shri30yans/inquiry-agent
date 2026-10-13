import { useState } from "react";
import { Sparkles } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import type { AssistantDraft } from "../api";
import { DraftSources } from "./DraftSources";
import { RejectDraftForm } from "./RejectDraftForm";
import styles from "./DraftCard.module.css";

interface DraftCardProps {
  draft: AssistantDraft;
  /** True while this draft is loaded in the composer. */
  inUse: boolean;
  onUse: (draft: AssistantDraft) => void;
}

export function DraftCard({ draft, inUse, onUse }: DraftCardProps) {
  const [rejecting, setRejecting] = useState(false);
  const questions = draft.unanswered_questions ?? [];
  const facts = draft.knowledge_context ?? [];

  return (
    <article className={styles.card} data-in-use={inUse || undefined}>
      <header className={styles.meta}>
        <Sparkles size={14} aria-hidden />
        <span>{draft.category ?? "Suggested reply"}</span>
        {draft.confidence !== null ? <span>{Math.round(draft.confidence * 100)}% confidence</span> : null}
      </header>
      <p className={styles.body}>{draft.body_text}</p>
      {draft.rationale ? <p className={styles.rationale}>{draft.rationale}</p> : null}
      {questions.length ? (
        <div className={styles.questions}>
          <p className={styles.questionsTitle}>Check before sending</p>
          <ul>
            {questions.map((question) => (
              <li key={question}>{question}</li>
            ))}
          </ul>
        </div>
      ) : null}
      {facts.length ? <DraftSources facts={facts} /> : null}
      {rejecting ? (
        <RejectDraftForm
          draftId={draft.id}
          onCancel={() => {
            setRejecting(false);
          }}
        />
      ) : (
        <div className={styles.actions}>
          <Button
            size="sm"
            variant="primary"
            disabled={inUse}
            onClick={() => {
              onUse(draft);
            }}
          >
            {inUse ? "In the composer" : "Use draft"}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              setRejecting(true);
            }}
          >
            Reject
          </Button>
        </div>
      )}
    </article>
  );
}
