import { useSearchParams } from "react-router";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { useAnalytics } from "./api";
import { AnalyticsReport } from "./AnalyticsReport";
import { parsePeriod, PERIODS, periodLabel, DEFAULT_PERIOD } from "./period";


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
    <main className="mx-auto grid min-h-0 w-full max-w-[1480px] content-start gap-8 overflow-auto px-[clamp(1.25rem,4vw,3.5rem)] py-[clamp(1.5rem,3vw,2.25rem)] pb-12 max-sm:gap-6 max-sm:px-4 max-sm:py-6">
      <PageHeader title="Insights" description="How well conversations are handled, by whom, and where people are still needed. Calculated from the records stored in this workspace." actions={<Select value={String(days)} onValueChange={choosePeriod}><SelectTrigger aria-label="Period" className="w-full sm:w-48"><SelectValue /></SelectTrigger><SelectContent>{PERIODS.map((option) => <SelectItem key={option} value={String(option)}>{periodLabel(option)}</SelectItem>)}</SelectContent></Select>} />
      {analytics.isPending ? (
        <LoadingState label="Loading analytics" />
      ) : analytics.isError ? (
        <ErrorState error={analytics.error} onRetry={() => void analytics.refetch()} />
      ) : (
        <div className="grid gap-8" aria-busy={analytics.isPlaceholderData || undefined}>
          <AnalyticsReport data={analytics.data} days={parsePeriod(String(analytics.data.period_days))} />
          <p className="text-sm text-muted-foreground">A dash means there is not yet enough data for an average or rate.</p>
        </div>
      )}
    </main>
  );
}
