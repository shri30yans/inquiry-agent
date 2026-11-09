import { useId, type ReactNode } from "react";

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
    <section id={id} className="scroll-mt-6 rounded-lg border border-border p-4 sm:p-5" aria-labelledby={headingId} tabIndex={-1}>
      <span className="mb-3 grid size-7 place-items-center rounded-full bg-muted text-xs font-semibold" aria-hidden>
        {step}
      </span>
      <div className="grid gap-2">
        <h3 id={headingId} className="font-semibold">
          {title}
        </h3>
        {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
        <div className="grid gap-4">{children}</div>
      </div>
    </section>
  );
}
