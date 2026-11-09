import { formatMinutes, formatNumber, formatPercent } from "@/shared/lib/format";
import { cn } from "@/shared/lib/cn";
import type { Analytics } from "./api";
import { SegmentedBar } from "./HandlingBreakdown";
import { automationRate, formatHours, type HandlingShare } from "./metrics";

function Headline({ label, value, hint, children, className }: { label: string; value: string; hint: string; children?: React.ReactNode; className?: string }) {
  return (
    <div className={cn("grid min-w-0 content-start gap-3 rounded-xl border border-border bg-card p-5 shadow-card", className)}>
      <dl className="grid gap-1">
        <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
        <dd className="font-heading text-5xl font-normal tracking-[-0.04em] tabular-nums">{value}</dd>
        <dd className="text-xs leading-relaxed text-muted-foreground">{hint}</dd>
      </dl>
      {children}
    </div>
  );
}

function SubFigure({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-t border-border pt-2 text-sm">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-semibold tabular-nums">{value}</dd>
    </div>
  );
}

/** The three figures that answer "is this working?" before any detail. */
export function HeadlineCards({ data, shares }: { data: Analytics; shares: HandlingShare[] }) {
  const { conversations: c, drafts: d, handoffs } = data;
  const handled = shares.reduce((sum, share) => sum + share.count, 0);
  const sendShare = d.sent + d.rejected;
  return (
    <div className="grid gap-4 lg:grid-cols-3">
      <Headline label="Handled without a person" value={formatPercent(automationRate(shares))} hint={`${formatNumber(shares.filter((s) => s.key === "known_answer" || s.key === "agent").reduce((sum, s) => sum + s.count, 0))} of ${formatNumber(handled)} conversations answered by a known answer or the AI agent`}>
        <SegmentedBar shares={shares} />
      </Headline>
      <Headline label="Average first response" value={formatMinutes(c.average_first_response_minutes)} hint="From a conversation's first inbound message to the next message sent">
        <dl className="grid gap-2">
          <SubFigure label="Average time to resolve" value={formatHours(c.average_resolution_hours)} />
          <SubFigure label="Median time to teammate reply" value={formatMinutes(handoffs.median_reply_minutes)} />
        </dl>
      </Headline>
      <Headline label="Send rate" value={formatPercent(d.send_rate_percent)} hint="AI replies sent ÷ (sent + rejected)">
        <div className="h-2.5 overflow-hidden rounded-full bg-muted" role="img" aria-label={`${formatNumber(d.sent)} sent of ${formatNumber(sendShare)} decided`}>
          <span className="block h-full rounded-full bg-chart-1" style={{ width: `${d.send_rate_percent ?? 0}%` }} />
        </div>
      </Headline>
    </div>
  );
}
