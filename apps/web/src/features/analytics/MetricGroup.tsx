import { useId, type ReactNode } from "react";

interface MetricGroupProps {
  title: string;
  description: ReactNode;
  children: ReactNode;
}

/** A titled card of related figures, divided by hairlines instead of boxed one by one. */
export function MetricGroup({ title, description, children }: MetricGroupProps) {
  const headingId = useId();
  return (
    <section className="min-w-0 overflow-hidden rounded-xl border border-border bg-card shadow-card" aria-labelledby={headingId}>
      <header className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b border-border px-5 py-4">
        <h2 id={headingId} className="text-base font-semibold tracking-tight">{title}</h2>
        <p className="text-sm text-muted-foreground">{description}</p>
      </header>
      <dl className="grid grid-cols-1 gap-px bg-border sm:grid-cols-2 xl:grid-cols-[repeat(auto-fit,minmax(11rem,1fr))]">{children}</dl>
    </section>
  );
}

/** One figure in a group. The hint states exactly how it is calculated. */
export function Metric({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="grid content-start gap-1.5 bg-card p-5">
      <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
      <dd className="text-2xl font-semibold tabular-nums tracking-tight">{value}</dd>
      <dd className="text-xs leading-relaxed text-muted-foreground">{hint}</dd>
    </div>
  );
}
