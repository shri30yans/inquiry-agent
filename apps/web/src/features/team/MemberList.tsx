import { useState } from "react";
import type { Role } from "@/features/session/api";
import { useSession } from "@/features/session/useSession";
import { memberName, type Member } from "@/features/members/api";
import { Button } from "@/shared/ui/button";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { initials } from "@/shared/lib/format";
import { roleLabels, useTeamMutations } from "./api";
import { RoleSelect } from "./RoleSelect";
import type { TeamPresence } from "./presence";

export function MemberList({ members, presence, canManage }: { members: Member[]; presence: TeamPresence[]; canManage: boolean }) {
  const session = useSession();
  const { changeRole, remove } = useTeamMutations();
  const [removing, setRemoving] = useState<Member | null>(null);
  const currentUserId = session.data?.user.id;

  function updateRole(member: Member, role: Role) {
    changeRole.mutate(
      { userId: member.id, role },
      {
        onSuccess: () => { toast.success(`${memberName(member)} is now ${roleLabels[role].toLowerCase()}.`); },
        onError: (error) => { toast.error(errorMessage(error)); },
      },
    );
  }

  function confirmRemove() {
    if (!removing) return;
    const member = removing;
    remove.mutate(member.id, {
      onSuccess: () => {
        toast.success(`Removed ${memberName(member)} from the account.`);
        setRemoving(null);
      },
      onError: (error) => { toast.error(errorMessage(error)); },
    });
  }

  return (
    <>
      <ul className="divide-y divide-border">
        {members.map((member) => {
          const isSelf = member.id === currentUserId;
          const availability = presence.find((item) => item.user_id === member.id);
          return (
            <li key={member.id} className="flex min-w-0 flex-wrap items-center gap-3 px-5 py-3 max-sm:px-4">
              <span className="grid size-8 shrink-0 place-items-center rounded-full bg-primary/10 text-xs font-semibold text-primary" aria-hidden>
                {initials(memberName(member))}
              </span>
              <span className="grid min-w-0 flex-1">
                <strong className="truncate">
                  {memberName(member)}
                  {isSelf ? <span className="font-normal text-muted-foreground"> (you)</span> : null}
                </strong>
                <span className="truncate text-sm text-muted-foreground">{member.email}</span>
                <span className="text-xs text-muted-foreground">{availability?.available ? "Available" : "Away"}</span>
              </span>
              {canManage ? (
                <>
                  <RoleSelect
                    label={`Role for ${memberName(member)}`}
                    value={member.role}
                    disabled={changeRole.isPending}
                    onChange={(role) => { updateRole(member, role); }}
                  />
                  <Button size="sm" variant="destructive" onClick={() => { setRemoving(member); }}>
                    {isSelf ? "Leave" : "Remove"}
                  </Button>
                </>
              ) : (
                <span className="text-sm text-muted-foreground">{roleLabels[member.role]}</span>
              )}
            </li>
          );
        })}
      </ul>

      <AlertDialog open={removing !== null} onOpenChange={(open) => { if (!open && !remove.isPending) setRemoving(null); }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{removing?.id === currentUserId ? "Leave this account?" : `Remove ${removing ? memberName(removing) : ""}?`}</AlertDialogTitle>
            <AlertDialogDescription>They lose access immediately. Their past replies and assignments stay in the history. You can invite them again later.</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={remove.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction disabled={remove.isPending} onClick={(event) => { event.preventDefault(); confirmRemove(); }}>Remove access</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
