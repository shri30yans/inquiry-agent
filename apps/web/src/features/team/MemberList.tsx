import { useState } from "react";
import type { Role } from "@/features/session/api";
import { useSession } from "@/features/session/useSession";
import { memberName, type Member } from "@/features/members/api";
import { Button } from "@/shared/ui/Button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { initials } from "@/shared/lib/format";
import { roleLabels, useTeamMutations } from "./api";
import { RoleSelect } from "./RoleSelect";
import styles from "./Team.module.css";

export function MemberList({ members, canManage }: { members: Member[]; canManage: boolean }) {
  const session = useSession();
  const toast = useToast();
  const { changeRole, remove } = useTeamMutations();
  const [removing, setRemoving] = useState<Member | null>(null);
  const currentUserId = session.data?.user.id;

  function updateRole(member: Member, role: Role) {
    changeRole.mutate(
      { userId: member.id, role },
      {
        onSuccess: () => { toast.success(`${memberName(member)} is now ${roleLabels[role].toLowerCase()}.`); },
        onError: (error) => { toast.error(errorText(error)); },
      },
    );
  }

  function confirmRemove() {
    if (!removing) return;
    const member = removing;
    remove.mutate(member.id, {
      onSuccess: () => {
        toast.success(`Removed ${memberName(member)} from the workspace.`);
        setRemoving(null);
      },
      onError: (error) => { toast.error(errorText(error)); },
    });
  }

  return (
    <>
      <ul className={styles.rows}>
        {members.map((member) => {
          const isSelf = member.id === currentUserId;
          return (
            <li key={member.id} className={styles.row}>
              <span className={styles.avatar} aria-hidden>
                {initials(memberName(member))}
              </span>
              <span className={styles.identity}>
                <strong>
                  {memberName(member)}
                  {isSelf ? <span className={styles.you}> (you)</span> : null}
                </strong>
                <span>{member.email}</span>
              </span>
              {canManage ? (
                <>
                  <RoleSelect
                    label={`Role for ${memberName(member)}`}
                    value={member.role}
                    disabled={changeRole.isPending}
                    onChange={(role) => { updateRole(member, role); }}
                  />
                  <Button size="sm" variant="danger" onClick={() => { setRemoving(member); }}>
                    {isSelf ? "Leave" : "Remove"}
                  </Button>
                </>
              ) : (
                <span className={styles.role}>{roleLabels[member.role]}</span>
              )}
            </li>
          );
        })}
      </ul>

      <ConfirmDialog
        open={removing !== null}
        title={removing?.id === currentUserId ? "Leave this workspace?" : `Remove ${removing ? memberName(removing) : ""}?`}
        confirmLabel="Remove access"
        tone="danger"
        pending={remove.isPending}
        onConfirm={confirmRemove}
        onClose={() => { setRemoving(null); }}
      >
        <p>They lose access immediately. Their past replies and assignments stay in the history. You can invite them again later.</p>
      </ConfirmDialog>
    </>
  );
}
