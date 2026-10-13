import { formatNumber, formatPercent } from "@/shared/lib/format";
import { Panel } from "@/shared/ui/Page";
import { channelShares } from "./metrics";
import styles from "./ChannelBreakdown.module.css";

interface ChannelBreakdownProps {
  byChannel: Record<string, number>;
  periodLabel: string;
}

/** Inbound volume per channel. Bars only appear when there is something to compare. */
export function ChannelBreakdown({ byChannel, periodLabel }: ChannelBreakdownProps) {
  const shares = channelShares(byChannel);
  return (
    <Panel title="Inbound messages by channel" description={periodLabel}>
      {shares.length === 0 ? (
        <p className={styles.empty}>No customer messages arrived in this period.</p>
      ) : (
        <ul className={styles.list}>
          {shares.map((share) => (
            <li key={share.channel} className={styles.row}>
              <span className={styles.name}>{share.label}</span>
              <span className={styles.track} aria-hidden>
                <span className={styles.bar} style={{ width: `${Math.max(share.percent, 1)}%` }} />
              </span>
              <span className={styles.count}>
                {formatNumber(share.count)} <span className={styles.percent}>({formatPercent(share.percent)})</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}
