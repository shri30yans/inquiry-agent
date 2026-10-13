import { Link } from "react-router";
import { Sparkles } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { formatNumber, formatPercent } from "@/shared/lib/format";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { HOME_PERIOD_DAYS, useAssistantStatus, useHomeAnalytics, type HomeAnalytics } from "./api";
import styles from "./OverviewPage.module.css";

/** What the AI did: reply drafts it proposed and what staff did with them. */
export function AssistantPanel() {
  const path = useWorkspacePath();
  const analytics = useHomeAnalytics();
  const assistant = useAssistantStatus();

  return (
    <Panel
      title="Assistant drafts"
      description={`Last ${HOME_PERIOD_DAYS} days. The assistant only drafts; your team reviews and sends every reply.`}
      actions={<Link to={`${path("analytics")}?days=${HOME_PERIOD_DAYS}`} className={styles.panelLink}>Analytics</Link>}
    >
      {analytics.isPending ? (
        <LoadingState label="Loading draft activity" />
      ) : analytics.isError ? (
        <ErrorState error={analytics.error} onRetry={() => void analytics.refetch()} />
      ) : analytics.data.drafts.created === 0 ? (
        <NoDrafts enabled={assistant.data?.enabled} />
      ) : (
        <DraftStats drafts={analytics.data.drafts} />
      )}
    </Panel>
  );
}

function DraftStats({ drafts }: { drafts: HomeAnalytics["drafts"] }) {
  const rows: [string, string][] = [
    ["Drafts created", formatNumber(drafts.created)],
    ["Sent by your team", formatNumber(drafts.sent)],
    ["Edited, not yet sent", formatNumber(drafts.edited)],
    ["Rejected", formatNumber(drafts.rejected)],
    ["Send rate", formatPercent(drafts.send_rate_percent)],
  ];
  return (
    <dl className={styles.draftStats}>
      {rows.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** Explains an empty week: either the assistant is off, or it had nothing to draft for. */
function NoDrafts({ enabled }: { enabled: boolean | undefined }) {
  const { role } = useWorkspace();
  const path = useWorkspacePath();
  if (enabled === false) {
    return (
      <EmptyState
        icon={<Sparkles size={20} aria-hidden />}
        title="The reply assistant is off"
        description="When it is on, it drafts replies to new customer messages for your team to review."
        action={canManage(role) ? <Link to={path("settings", "assistant")}>Set up the assistant</Link> : undefined}
      />
    );
  }
  return (
    <EmptyState
      icon={<Sparkles size={20} aria-hidden />}
      title="No drafts this week"
      description="The assistant drafts when an open conversation's latest message is from a customer and no teammate has taken it over."
    />
  );
}
