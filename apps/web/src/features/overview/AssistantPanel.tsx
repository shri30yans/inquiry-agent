import { Link } from "react-router";
import { Sparkles } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { formatNumber, formatPercent } from "@/shared/lib/format";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { HOME_PERIOD_DAYS, useAssistantStatus, useHomeAnalytics, type AssistantStatus, type HomeAnalytics } from "./api";
import styles from "./OverviewPage.module.css";

/** Recent assistant reply suggestions and their delivery outcomes. */
export function AssistantPanel() {
  const path = useWorkspacePath();
  const analytics = useHomeAnalytics();
  const assistant = useAssistantStatus();

  return (
    <Panel
      title="Assistant replies"
      description={`Suggested replies and their outcomes from the last ${HOME_PERIOD_DAYS} days, including automatic sends.`}
      actions={<Link to={`${path("analytics")}?days=${HOME_PERIOD_DAYS}`} className={styles.panelLink}>Analytics</Link>}
    >
      {analytics.isPending ? (
        <LoadingState label="Loading assistant replies" />
      ) : analytics.isError ? (
        <ErrorState error={analytics.error} onRetry={() => void analytics.refetch()} />
      ) : analytics.data.drafts.created === 0 ? (
        <NoDrafts assistant={assistant.data} />
      ) : (
        <DraftStats drafts={analytics.data.drafts} />
      )}
    </Panel>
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

/** Explains an empty week: the assistant is off, or there were no drafts. */
function NoDrafts({ assistant }: { assistant: AssistantStatus | undefined }) {
  const { role } = useWorkspace();
  const path = useWorkspacePath();
  if (assistant && assistant.email_reply_mode === "off" && assistant.whatsapp_reply_mode === "off" && assistant.website_reply_mode === "off") {
    return (
      <EmptyState
        icon={<Sparkles size={20} aria-hidden />}
        title="The reply assistant is off"
        description="Choose a reply behavior independently for email, WhatsApp, and website visitors."
        action={canManage(role) ? <Link to={path("settings", "assistant")}>Set up the assistant</Link> : undefined}
      />
    );
  }
  return (
    <EmptyState
      icon={<Sparkles size={20} aria-hidden />}
      title="No assistant replies this week"
      description="The assistant prepares replies when an open conversation's latest message is from a customer and no teammate has taken it over. Depending on your settings, a reply may be sent automatically or held for review."
    />
  );
}
