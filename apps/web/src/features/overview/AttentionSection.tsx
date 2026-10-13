import { Link } from "react-router";
import { CheckCircle2 } from "lucide-react";
import { useWorkspacePath } from "@/features/session/workspace";
import { formatNumber } from "@/shared/lib/format";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useAttentionQueue, useHomeAnalytics } from "./api";
import { AttentionList } from "./AttentionList";
import { countOverdue } from "./home";
import { StatLink } from "./StatLink";
import styles from "./OverviewPage.module.css";

const PREVIEW_SIZE = 5;

/** What needs a person now: counts that open filtered lists, then the most urgent escalations. */
export function AttentionSection({ now }: { now: Date }) {
  const path = useWorkspacePath();
  const queue = useAttentionQueue();
  const analytics = useHomeAnalytics();
  const conversations = analytics.data?.conversations;
  const overdue = queue.data ? countOverdue(queue.data, now) : undefined;

  return (
    <section className={styles.section} aria-labelledby="home-attention">
      <h2 id="home-attention" className={styles.sectionTitle}>
        Needs you now
      </h2>
      <div className={styles.stats}>
        <StatLink
          label="Needs attention"
          value={formatNumber(queue.data?.length)}
          detail="Escalated conversations waiting for a person"
          to={path("escalations")}
          tone={queue.data?.length ? "warning" : undefined}
        />
        <StatLink
          label="Overdue SLAs"
          value={formatNumber(overdue)}
          detail="Escalations past their response deadline"
          to={`${path("escalations")}?filter=overdue`}
          tone={overdue ? "danger" : undefined}
        />
        <StatLink
          label="Unassigned"
          value={formatNumber(conversations?.unassigned)}
          detail="Active conversations without an owner"
          to={`${path("inbox")}?assignee=unassigned`}
          tone={conversations?.unassigned ? "warning" : undefined}
        />
        <StatLink
          label="Open"
          value={formatNumber(conversations?.open)}
          detail="Customers waiting on your team"
          to={`${path("inbox")}?status=open`}
        />
      </div>
      {analytics.isError ? <InlineError message="Unassigned and open counts could not be loaded." onRetry={() => void analytics.refetch()} /> : null}
      <Panel
        title="Most urgent"
        description="Overdue first, then the nearest SLA."
        actions={<Link to={path("escalations")} className={styles.panelLink}>View all</Link>}
      >
        {queue.isPending ? (
          <LoadingState label="Loading escalations" />
        ) : queue.isError ? (
          <ErrorState error={queue.error} onRetry={() => void queue.refetch()} />
        ) : queue.data.length === 0 ? (
          <EmptyState
            icon={<CheckCircle2 size={20} aria-hidden />}
            title="Nothing is escalated"
            description="Conversations appear here when an escalation rule matches, an automation escalates, or a teammate escalates from the inbox."
          />
        ) : (
          <AttentionList items={queue.data.slice(0, PREVIEW_SIZE)} now={now} />
        )}
      </Panel>
    </section>
  );
}

function InlineError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <p className={styles.inlineError} role="alert">
      {message}{" "}
      <button type="button" className={styles.textButton} onClick={onRetry}>
        Try again
      </button>
    </p>
  );
}
