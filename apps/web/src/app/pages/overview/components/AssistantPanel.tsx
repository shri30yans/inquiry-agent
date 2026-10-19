import { Link } from "react-router";
import { Sparkles } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { formatNumber, formatPercent } from "@/shared/lib/format";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { HOME_PERIOD_DAYS, useHandlingStatus, useHomeAnalytics, type HandlingStatus, type HomeAnalytics } from "./api";

/** Recent assistant reply suggestions and their delivery outcomes. */
export function AssistantPanel() {
  const path = useAccountPath();
  const analytics = useHomeAnalytics();
  const handling = useHandlingStatus();

  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-3"><div className="grid gap-1"><CardTitle>AI replies</CardTitle><CardDescription>{`AI suggestions and their outcomes from the last ${HOME_PERIOD_DAYS} days, including automatic sends. Fixed known answers are excluded.`}</CardDescription></div><Link to={`${path("insights")}?days=${HOME_PERIOD_DAYS}`} className="text-sm font-medium text-primary underline-offset-4 hover:underline">Insights</Link></CardHeader>
      <CardContent className="p-0">
      {analytics.isPending ? (
        <LoadingState label="Loading assistant replies" />
      ) : analytics.isError ? (
        <ErrorState error={analytics.error} onRetry={() => void analytics.refetch()} />
      ) : analytics.data.drafts.created === 0 ? (
        <NoDrafts handling={handling.data} />
      ) : (
        <DraftStats drafts={analytics.data.drafts} />
      )}
      </CardContent>
    </Card>
  );
}

function DraftStats({ drafts }: { drafts: HomeAnalytics["drafts"] }) {
  const rows: [string, string][] = [
    ["Drafts created", formatNumber(drafts.created)],
    ["Sent", formatNumber(drafts.sent)],
    ["Edited, not yet sent", formatNumber(drafts.edited)],
    ["Rejected", formatNumber(drafts.rejected)],
    ["Send rate", formatPercent(drafts.send_rate_percent)],
  ];
  return (
    <dl className="grid grid-cols-2 gap-3 p-5 sm:grid-cols-3 max-sm:p-4">
      {rows.map(([label, value]) => (
        <div key={label} className="rounded-lg border border-border p-3">
          <dt className="text-xs text-muted-foreground">{label}</dt>
          <dd className="mt-1 text-lg font-semibold tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** Explains an empty week: the assistant is off, or there were no drafts. */
function NoDrafts({ handling }: { handling: HandlingStatus | undefined }) {
  const { role } = useWorkspace();
  const path = useAccountPath();
  if (handling && handling.policies.every((policy) => policy.response_mode === "human")) {
    return (
      <EmptyState
        icon={<Sparkles size={20} aria-hidden />}
        title="No AI response policy enabled"
        description="Choose a response policy with an AI agent, then select it on a channel."
        action={canManage(role) ? <Link to={path("assistant", "policies")}>Change reply behavior</Link> : undefined}
      />
    );
  }
  return (
    <EmptyState
      icon={<Sparkles size={20} aria-hidden />}
      title="No AI replies this week"
      description="AI replies are generated when an open conversation's latest message is from a customer and no teammate has taken it over. A response policy decides whether an AI reply needs approval or can be sent automatically."
    />
  );
}
