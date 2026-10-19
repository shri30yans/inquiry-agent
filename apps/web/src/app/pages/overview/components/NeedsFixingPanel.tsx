import { Link } from "react-router";
import { AlertTriangle, CheckCircle2, PlugZap } from "lucide-react";
import { useChannels } from "@/features/channels/api";
import { useAccountPath } from "@/features/session/workspace";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useWorkspaceHealth } from "./api";
import { channelProblems, fixItems, type FixItem } from "./home";

/** What is broken and needs a person: connections, uncertain replies, failed runs and drafting. */
export function NeedsFixingPanel() {
  const path = useAccountPath();
  const channels = useChannels();
  const health = useWorkspaceHealth();
  const channelsPath = path("channels");

  return (
    <Card>
      <CardHeader><CardTitle>Needs fixing</CardTitle><CardDescription>Problems that stop customer work, with where to fix each one.</CardDescription></CardHeader>
      <CardContent className="p-0">
      {channels.isPending || health.isPending ? (
        <LoadingState label="Checking the account" />
      ) : channels.isError ? (
        <ErrorState error={channels.error} onRetry={() => void channels.refetch()} />
      ) : health.isError ? (
        <ErrorState error={health.error} onRetry={() => void health.refetch()} />
      ) : channels.data.length === 0 ? (
        <EmptyState
          icon={<PlugZap size={20} aria-hidden />}
          title="No channels yet"
          description="Connect your website widget, email inbox, or WhatsApp number to start receiving customer messages."
          action={<Link to={channelsPath}>Connect a channel</Link>}
        />
      ) : (
        <FixList items={fixItems(channelProblems(channels.data), health.data)} />
      )}
      </CardContent>
    </Card>
  );
}

function FixList({ items }: { items: FixItem[] }) {
  const path = useAccountPath();
  if (items.length === 0) {
    return (
      <p className="flex items-start gap-3 p-5 text-sm text-muted-foreground max-sm:p-4">
        <CheckCircle2 size={18} aria-hidden />
        Nothing is broken. Channels are connected and recent sends, syncs and message rules completed.
      </p>
    );
  }
  return (
    <ul className="divide-y divide-border">
      {items.map((item) => (
        <li key={item.key} className="grid grid-cols-[auto_1fr_auto] items-start gap-3 p-4 max-sm:grid-cols-[auto_1fr]">
          <AlertTriangle size={18} aria-hidden className="mt-0.5 text-destructive" />
          <div className="grid gap-1">
            <strong>{item.title}</strong>
            <span className="text-sm text-muted-foreground">{item.detail}</span>
          </div>
          <Link to={path(...item.to)} className="text-sm font-medium text-primary underline-offset-4 hover:underline max-sm:col-start-2" aria-label={`${item.action}: ${item.title}`}>
            {item.action}
          </Link>
        </li>
      ))}
    </ul>
  );
}
