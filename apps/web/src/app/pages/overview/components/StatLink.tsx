import { Link } from "react-router";
import { ArrowUpRight } from "lucide-react";

interface StatLinkProps {
  label: string;
  /** Pre-formatted; "—" while unknown. */
  value: string;
  detail: string;
  to: string;
  tone?: "warning" | "danger";
}

/** A headline count that opens the list it counts. */
export function StatLink({ label, value, detail, to, tone }: StatLinkProps) {
  return (
    <Link to={to} className="group relative grid min-h-32 content-start gap-2 rounded-xl border border-border bg-card p-4 text-card-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" data-tone={tone}>
      <span className="text-sm font-medium">{label}</span>
      <strong className="text-2xl font-semibold tabular-nums tracking-tight">{value}</strong>
      <span className="pr-6 text-xs leading-relaxed text-muted-foreground">{detail}</span>
      <ArrowUpRight size={16} aria-hidden className="absolute right-4 top-4 text-muted-foreground" />
    </Link>
  );
}
