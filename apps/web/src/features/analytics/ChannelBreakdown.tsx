import { formatNumber, formatPercent } from "@/shared/lib/format";
import { channelShares } from "./metrics";

interface ChannelBreakdownProps {
  byChannel: Record<string, number>;
  periodLabel: string;
}

/** Inbound volume per channel. Bars only appear when there is something to compare. */
export function ChannelBreakdown({ byChannel, periodLabel }: ChannelBreakdownProps) {
  const shares = channelShares(byChannel);
  return (
    <section className="min-w-0 rounded-xl border border-border bg-card text-card-foreground shadow-[var(--shadow-card)]" aria-labelledby="channel-breakdown-title">
      <header className="border-b border-border px-5 py-[18px] max-sm:px-4">
        <h2 id="channel-breakdown-title" className="text-base font-semibold tracking-tight">Inbound messages by channel</h2>
        <p className="mt-1 text-sm text-muted-foreground">{periodLabel}</p>
      </header>
      {shares.length === 0 ? (
        <p className="p-5 text-sm text-muted-foreground max-sm:p-4">No customer messages arrived in this period.</p>
      ) : (
        <ul className="grid gap-4 p-5 max-sm:p-4">
          {shares.map((share) => (
            <li key={share.channel} className="grid grid-cols-[6rem_minmax(4rem,1fr)_8rem] items-center gap-3 max-sm:grid-cols-[5rem_minmax(3rem,1fr)_6.5rem]">
              <span className="text-sm font-medium">{share.label}</span>
              <span className="h-2 overflow-hidden rounded-full bg-muted" role="img" aria-label={`${share.label}: ${formatPercent(share.percent)} of inbound messages`}>
                <span className="block h-full rounded-full bg-chart-1" style={{ width: `${Math.max(share.percent, 1)}%` }} />
              </span>
              <span className="text-right text-sm tabular-nums">
                {formatNumber(share.count)} <span className="text-muted-foreground">({formatPercent(share.percent)})</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
