import { useSearchParams } from "react-router";
import { Page } from "@/shared/ui/Page";
import { SelectField } from "@/shared/ui/Field";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useAnalytics } from "./api";
import { AnalyticsReport } from "./AnalyticsReport";
import { parsePeriod, PERIODS, periodLabel, DEFAULT_PERIOD } from "./period";
import styles from "./AnalyticsPage.module.css";

/** Workspace performance for a chosen period. The period is a URL parameter so a view can be shared. */
export function AnalyticsPage() {
  const [params, setParams] = useSearchParams();
  const days = parsePeriod(params.get("days"));
  const analytics = useAnalytics(days);

  function choosePeriod(value: string) {
    const next = parsePeriod(value);
    setParams(next === DEFAULT_PERIOD ? {} : { days: String(next) }, { replace: true });
  }

  return (
    <Page
      title="Analytics"
      description="How conversations, escalations, assistant drafts and leads are going, calculated from the records stored in this workspace."
      actions={
        <div className={styles.period}>
          <SelectField label="Period" value={String(days)} onChange={(event) => { choosePeriod(event.target.value); }}>
            {PERIODS.map((option) => (
              <option key={option} value={option}>
                {periodLabel(option)}
              </option>
            ))}
          </SelectField>
        </div>
      }
    >
      {analytics.isPending ? (
        <LoadingState label="Loading analytics" />
      ) : analytics.isError ? (
        <ErrorState error={analytics.error} onRetry={() => void analytics.refetch()} />
      ) : (
        <div className={styles.report} aria-busy={analytics.isPlaceholderData || undefined}>
          <AnalyticsReport data={analytics.data} days={parsePeriod(String(analytics.data.period_days))} />
          <p className={styles.footnote}>A dash means there is not yet enough data for an average or rate.</p>
        </div>
      )}
    </Page>
  );
}
