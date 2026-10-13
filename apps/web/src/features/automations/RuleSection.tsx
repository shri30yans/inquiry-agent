import { useId, type ReactNode } from "react";
import styles from "./RuleSection.module.css";

interface RuleSectionProps {
  step: string;
  title: string;
  description?: ReactNode;
  children: ReactNode;
  /** Lets the rule map move focus to this section. */
  id: string;
}

/** One numbered part of a rule: when, if, then, otherwise. */
export function RuleSection({ step, title, description, children, id }: RuleSectionProps) {
  const headingId = useId();
  return (
    <section id={id} className={styles.section} aria-labelledby={headingId} tabIndex={-1}>
      <span className={styles.step} aria-hidden>
        {step}
      </span>
      <div className={styles.body}>
        <h3 id={headingId} className={styles.title}>
          {title}
        </h3>
        {description ? <p className={styles.description}>{description}</p> : null}
        <div className={styles.content}>{children}</div>
      </div>
    </section>
  );
}
