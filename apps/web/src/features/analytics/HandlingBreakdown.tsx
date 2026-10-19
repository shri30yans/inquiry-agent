import { formatNumber, formatPercent } from "@/shared/lib/format";
import { cn } from "@/shared/lib/cn";
import type { HandlingKey, HandlingShare } from "./metrics";

/** One categorical hue per handler, always in this order. Status colours stay reserved. */
export const handlingColor: Record<HandlingKey, string> = {
  known_answer: "bg-chart-2",
  agent: "bg-chart-1",
  teammate: "bg-chart-5",
  handed_off: "bg-chart-3",
  no_reply: "bg-muted-foreground/30",
};

/** A segmented bar with a 2px surface gap between fills, so adjacent segments never merge. */
export function SegmentedBar({ shares, className }: { shares: HandlingShare[]; className?: string }) {
  return (
    <div className={cn("flex h-2.5 gap-0.5 overflow-hidden rounded-full", className)} role="img" aria-label={shares.map((share) => `${share.label} ${formatPercent(share.percent)}`).join(", ")}>
      {shares.filter((share) => share.count > 0).map((share) => <span key={share.key} className={cn("h-full first:rounded-l-full last:rounded-r-full", handlingColor[share.key])} style={{ width: `${share.percent}%` }} />)}
    </div>
  );
}

export function HandlingBreakdown({ shares, periodLabel }: { shares: HandlingShare[]; periodLabel: string }) {
  return (
    <section className="min-w-0 rounded-xl border border-border bg-card shadow-card" aria-labelledby="handling-title">
      <header className="border-b border-border px-5 py-4">
        <h2 id="handling-title" className="text-base font-semibold tracking-tight">Who handled conversations</h2>
        <p className="mt-1 text-sm text-muted-foreground">Conversations first received in the {periodLabel.toLowerCase()}</p>
      </header>
      {shares.length === 0 ? (
        <p className="p-5 text-sm text-muted-foreground">No conversations were received in this period.</p>
      ) : (
        <div className="grid gap-5 p-5">
          <SegmentedBar shares={shares} className="h-4" />
          <dl className="grid gap-3">
            {shares.map((share) => (
              <div key={share.key} className="flex items-center gap-3 text-sm">
                <span className={cn("size-2.5 shrink-0 rounded-sm", handlingColor[share.key])} aria-hidden />
                <dt className="font-medium">{share.label}</dt>
                <dd className="ml-auto tabular-nums">{formatNumber(share.count)} <span className="text-muted-foreground">({formatPercent(share.percent)})</span></dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </section>
  );
}
