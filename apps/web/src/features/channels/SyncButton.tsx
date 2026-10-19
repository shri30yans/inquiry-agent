import { RefreshCw } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useSyncEmailChannel, type EmailSyncResult } from "./api";
import type { Channel } from "@/shared/api/channelTypes";
import { channelTitle } from "./status";

export function syncOutcome(result: EmailSyncResult): string {
  if (result.created === 0) return "Synced: no new messages";
  return `Synced ${result.created} new message${result.created === 1 ? "" : "s"}`;
}

/** Fetches new mail for one inbox on request. */
export function SyncButton({ channel }: { channel: Channel }) {
  const sync = useSyncEmailChannel();
  const run = () => {
    sync.mutate(channel.id, {
      onSuccess: (result) => { toast.success(syncOutcome(result)); },
      onError: (error) => { toast.error(`Sync failed: ${errorMessage(error)}`); },
    });
  };
  return (
    <Button
      size="sm"
      disabled={sync.isPending}
      onClick={run}
      aria-label={`Sync now: ${channelTitle(channel)}`}
    >
      <RefreshCw size={14} aria-hidden />
      {sync.isPending ? "Syncing…" : "Sync now"}
    </Button>
  );
}
