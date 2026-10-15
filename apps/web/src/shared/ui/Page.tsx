import type { ReactNode } from "react";

interface PageProps {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  /** Full-bleed pages (inbox) manage their own padding and scrolling. */
  layout?: "padded" | "full";
}

/** The standard frame for a workspace screen: one h1, an optional summary and actions. */
export function Page({ title, description, actions, children, layout = "padded" }: PageProps) {
  if (layout === "full") {
    return (
      <div className="flex min-h-0 min-w-0 flex-1 overflow-hidden">
        <h1 className="visually-hidden">{title}</h1>
        {children}
      </div>
    );
  }
  return (
    <div className="mx-auto grid min-h-0 w-full max-w-[1480px] flex-1 content-start gap-8 overflow-auto px-[clamp(1.25rem,4vw,3.5rem)] py-[clamp(1.5rem,3vw,2.25rem)] pb-12 max-sm:gap-6 max-sm:px-4 max-sm:py-6">
      <header className="flex flex-wrap items-end justify-between gap-4 max-sm:items-start">
        <div>
          <h1 className="font-heading text-[clamp(1.75rem,2.1vw,2.125rem)] font-semibold leading-tight tracking-[-0.035em]">{title}</h1>
          {description ? <p className="mt-2 max-w-[72ch] text-muted-foreground leading-relaxed">{description}</p> : null}
        </div>
        {actions ? <div className="flex flex-wrap gap-2 max-sm:w-full">{actions}</div> : null}
      </header>
      {children}
    </div>
  );
}

interface PanelProps {
  title?: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
}

/** A bordered section within a page. */
export function Panel({ title, description, actions, children }: PanelProps) {
  return (
    <section className="min-w-0 rounded-xl border border-border bg-card text-card-foreground shadow-[var(--shadow-card)]">
      {title ? (
        <header className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2 border-b border-border px-5 py-[18px] max-sm:px-4">
          <div className="min-w-0 flex-[1_1_240px]">
            <h2 className="text-base font-semibold tracking-[-0.015em]">{title}</h2>
            {description ? <p className="mt-1 text-sm text-muted-foreground">{description}</p> : null}
          </div>
          {actions ? <div className="ml-auto flex flex-wrap items-center justify-end gap-2">{actions}</div> : null}
        </header>
      ) : null}
      {children}
    </section>
  );
}
