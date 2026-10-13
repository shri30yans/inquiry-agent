import type { KnowledgeFact } from "../api";
import styles from "./DraftSources.module.css";

/** The published knowledge facts the assistant cited for a suggestion. */
export function DraftSources({ facts }: { facts: KnowledgeFact[] }) {
  return (
    <details className={styles.sources}>
      <summary className={styles.summary}>
        {facts.length === 1 ? "1 knowledge fact used" : `${facts.length} knowledge facts used`}
      </summary>
      <ul className={styles.list}>
        {facts.map((fact) => (
          <li key={`${fact.id}-${fact.version}`} className={styles.fact}>
            <p className={styles.title}>
              {isWebUrl(fact.source_url) ? (
                <a href={fact.source_url} target="_blank" rel="noopener noreferrer">
                  {fact.title}
                </a>
              ) : (
                fact.title
              )}
              <span className={styles.label}>
                {fact.source_label || fact.kind} · v{fact.version}
              </span>
            </p>
            <blockquote className={styles.body}>{fact.body}</blockquote>
          </li>
        ))}
      </ul>
    </details>
  );
}

/** Only http(s) links are rendered, so a stored source can never become a javascript: link. */
function isWebUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === "https:" || url.protocol === "http:";
  } catch {
    return false;
  }
}
