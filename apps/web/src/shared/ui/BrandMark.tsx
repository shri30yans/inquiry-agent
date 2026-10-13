import styles from "./BrandMark.module.css";

/** The Inquiry wordmark. The mark is a speech bubble with a check: a customer answered. */
export function BrandMark({ compact = false }: { compact?: boolean }) {
  return (
    <span className={styles.brand}>
      <svg className={styles.mark} viewBox="0 0 32 32" width="28" height="28" aria-hidden>
        <path d="M6 4h20a4 4 0 0 1 4 4v12a4 4 0 0 1-4 4H14l-7 5v-5H6a4 4 0 0 1-4-4V8a4 4 0 0 1 4-4Z" fill="currentColor" />
        <path d="m10.5 14.5 3.5 3.5 7.5-7.5" fill="none" stroke="#fff" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
      {compact ? <span className="visually-hidden">Inquiry</span> : <span className={styles.word}>Inquiry</span>}
    </span>
  );
}
