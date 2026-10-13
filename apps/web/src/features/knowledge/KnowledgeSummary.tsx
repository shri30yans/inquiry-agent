import type { KnowledgeItem } from "./api";
import { isCitable, isExpired } from "./describe";
import styles from "./KnowledgeSummary.module.css";

/** How much of the library the assistant can use right now. */
export function KnowledgeSummary({ items }: { items: KnowledgeItem[] }) {
  const now = new Date();
  const citable = items.filter((item) => isCitable(item, now)).length;
  const drafts = items.filter((item) => item.status === "draft").length;
  const expired = items.filter((item) => item.status === "published" && isExpired(item, now)).length;
  return (
    <section className={styles.summary} aria-label="Knowledge summary">
      <dl className={styles.stats}>
        <div>
          <dt>Available to the assistant</dt>
          <dd>{citable}</dd>
        </div>
        <div>
          <dt>Drafts to review</dt>
          <dd>{drafts}</dd>
        </div>
        <div>
          <dt>Expired</dt>
          <dd className={expired ? styles.warning : undefined}>{expired}</dd>
        </div>
      </dl>
      <p className={styles.note}>
        Reply drafts that were already written keep the exact facts they cited, even if those facts change later.
        {expired ? " Expired facts are no longer cited; publish a new version with a later expiry to use them again." : ""}
      </p>
    </section>
  );
}
