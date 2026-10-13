import { Link2 } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { EmptyState, errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { dateTime } from "@/shared/lib/format";
import { roleLabels, useTeamMutations, type InviteLink } from "./api";
import styles from "./Team.module.css";

export function InviteLinkList({ links }: { links: InviteLink[] }) {
  const toast = useToast();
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
    <ul className={styles.rows}>
      {links.map((link) => (
        <li key={link.id} className={styles.row}>
          <span className={styles.identity}>
            <strong>{link.note || `${roleLabels[link.role]} invite`}</strong>
            <span>
              {roleLabels[link.role]} · created {dateTime(link.created_at)} · expires {dateTime(link.expires_at)}
            </span>
          </span>
          <Button
            size="sm"
            variant="danger"
            disabled={revokeLink.isPending}
            onClick={() => {
              revokeLink.mutate(link.id, {
                onSuccess: () => { toast.success("Invite link revoked."); },
                onError: (error) => { toast.error(errorText(error)); },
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
