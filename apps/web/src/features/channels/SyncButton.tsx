import { RefreshCw } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useSyncEmailChannel, type Channel, type EmailSyncResult } from "./api";
import { channelTitle } from "./status";

export function syncOutcome(result: EmailSyncResult): string {
  if (result.created === 0) return "Synced: no new messages";
  return `Synced ${result.created} new message${result.created === 1 ? "" : "s"}`;
}

/** Fetches new mail for one inbox on request. */
export function SyncButton({ channel }: { channel: Channel }) {
  const sync = useSyncEmailChannel();
  const toast = useToast();
  const run = () => {
    sync.mutate(channel.id, {
      onSuccess: (result) => { toast.success(syncOutcome(result)); },
      onError: (error) => { toast.error(`Sync failed: ${errorText(error)}`); },
    });
  };
  return (
    <Button
      size="sm"
      icon={<RefreshCw size={14} aria-hidden />}
      pending={sync.isPending}
      onClick={run}
      aria-label={`Sync now: ${channelTitle(channel)}`}
    >
      Sync now
    </Button>
  );
}
