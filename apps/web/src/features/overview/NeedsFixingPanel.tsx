import { Link } from "react-router";
import { AlertTriangle, CheckCircle2, PlugZap } from "lucide-react";
import { useChannels } from "@/features/channels/api";
import { useWorkspacePath } from "@/features/session/workspace";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useWorkspaceHealth } from "./api";
import { channelProblems, fixItems, type FixItem } from "./home";
import styles from "./OverviewPage.module.css";

/** What is broken and needs a person: connections, uncertain replies, failed runs and drafting. */
export function NeedsFixingPanel() {
  const path = useWorkspacePath();
  const channels = useChannels();
  const health = useWorkspaceHealth();
  const settings = path("settings", "channels");

  return (
    <Panel title="Needs fixing" description="Problems that stop customer work, with where to fix each one.">
      {channels.isPending || health.isPending ? (
        <LoadingState label="Checking the workspace" />
      ) : channels.isError ? (
        <ErrorState error={channels.error} onRetry={() => void channels.refetch()} />
      ) : health.isError ? (
        <ErrorState error={health.error} onRetry={() => void health.refetch()} />
      ) : channels.data.length === 0 ? (
        <EmptyState
          icon={<PlugZap size={20} aria-hidden />}
          title="No channels yet"
          description="Connect an email inbox or WhatsApp number to start receiving customer messages."
          action={<Link to={settings}>Connect a channel</Link>}
        />
      ) : (
        <FixList items={fixItems(channelProblems(channels.data), health.data)} />
      )}
    </Panel>
  );
}

function FixList({ items }: { items: FixItem[] }) {
  const path = useWorkspacePath();
  if (items.length === 0) {
    return (
      <p className={styles.healthy}>
        <CheckCircle2 size={18} aria-hidden />
        Nothing is broken. Channels are connected and recent sends, syncs and automations completed.
      </p>
    );
  }
  return (
    <ul className={styles.problemList}>
      {items.map((item) => (
        <li key={item.key} className={styles.problem}>
          <AlertTriangle size={18} aria-hidden className={styles.problemIcon} />
          <div>
            <strong>{item.title}</strong>
            <span className={styles.problemDetail}>{item.detail}</span>
          </div>
          <Link to={path(...item.to)} className={styles.panelLink} aria-label={`${item.action}: ${item.title}`}>
            {item.action}
          </Link>
        </li>
      ))}
    </ul>
  );
}
