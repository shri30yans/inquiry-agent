import { Link2 } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui/empty-state";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { dateTime } from "@/shared/lib/format";
import { roleLabels, useTeamMutations, type InviteLink } from "./api";

export function InviteLinkList({ links }: { links: InviteLink[] }) {
  const { revokeLink } = useTeamMutations();

  if (!links.length) {
    return (
      <EmptyState
        icon={<Link2 size={20} aria-hidden />}
        title="No open invite links"
        description="Links you create appear here until they are used, revoked or expire."
      />
    );
  }

  return (
    <ul className="divide-y divide-border">
      {links.map((link) => (
        <li key={link.id} className="flex flex-wrap items-center gap-3 px-5 py-3 max-sm:px-4">
          <span className="grid min-w-0 flex-1 gap-1">
            <strong>{link.note || `${roleLabels[link.role]} invite`}</strong>
              <span className="text-sm text-muted-foreground">
              {roleLabels[link.role]} · created {dateTime(link.created_at)} · expires {dateTime(link.expires_at)}
            </span>
          </span>
          <Button
            size="sm"
            variant="destructive"
            disabled={revokeLink.isPending}
            onClick={() => {
              revokeLink.mutate(link.id, {
                onSuccess: () => { toast.success("Invite link revoked."); },
                onError: (error) => { toast.error(errorMessage(error)); },
              });
            }}
          >
            Revoke
          </Button>
        </li>
      ))}
    </ul>
  );
}
