import type { Lead } from "./api";
import { formatTotals, totalsByCurrency } from "./money";
import { isClosed } from "./stages";
import styles from "./PipelineSummary.module.css";

/** Open opportunities and their estimated value, per currency, for the leads on screen. */
export function PipelineSummary({ leads }: { leads: Lead[] }) {
  const open = leads.filter((lead) => !isClosed(lead.stage));
  const value = formatTotals(totalsByCurrency(open));
  return (
    <div className={styles.summary}>
      <dl className={styles.metrics}>
        <div className={styles.metric}>
          <dt>Open opportunities</dt>
          <dd>{open.length}</dd>
        </div>
        <div className={styles.metric}>
          <dt>Estimated open value</dt>
          <dd>{value || "No values recorded"}</dd>
        </div>
      </dl>
      <p className={styles.note}>
        Moving a lead between stages updates only the lead. It does not change the conversation status or message the customer.
      </p>
    </div>
  );
}
