import { useState } from "react";
import { UserPlus, Users } from "lucide-react";
import { useWorkspace } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useTeam } from "./api";
import { MemberList } from "./MemberList";
import { InviteLinkList } from "./InviteLinkList";
import { CreateInviteDialog } from "./CreateInviteDialog";
import { useTeamPresence } from "./presence";

/** Who belongs to the workspace, and invite links for adding teammates. */
export function TeamSettings() {
  const workspace = useWorkspace();
  const team = useTeam();
  const presence = useTeamPresence();
  const [inviting, setInviting] = useState(false);

  if (team.isPending) return <LoadingState label="Loading your team" />;
  if (team.isError) return <ErrorState error={team.error} onRetry={() => void team.refetch()} />;
  if (presence.isError) return <ErrorState error={presence.error} onRetry={() => void presence.refetch()} />;

  const { members, invite_links: links, can_manage: canManage } = team.data;
  return (
    <div className="grid gap-5">
      <Card>
        <CardHeader className="flex-row flex-wrap items-start justify-between gap-3">
          <div className="grid gap-1"><CardTitle>Team</CardTitle><CardDescription>{canManage ? "Invite teammates with a link and choose what each person can do." : "Only account owners can invite or manage teammates."}</CardDescription></div>
          {canManage ? <Button onClick={() => { setInviting(true); }}><UserPlus size={16} aria-hidden />Invite teammate</Button> : null}
        </CardHeader>
        <CardContent className="p-0">
        {members.length ? (
          <MemberList members={members} presence={presence.data ?? []} canManage={canManage} />
        ) : (
          <EmptyState icon={<Users size={20} aria-hidden />} title="No active members" description="Invite a teammate to share the inbox." />
        )}
        </CardContent>
      </Card>

      {canManage ? (
        <Card>
          <CardHeader><CardTitle>Open invite links</CardTitle><CardDescription>Each link works once and expires after 7 days. Revoke a link you shared by mistake.</CardDescription></CardHeader>
          <CardContent className="p-0">
          <InviteLinkList links={links} />
          </CardContent>
        </Card>
      ) : null}

      <CreateInviteDialog open={inviting} workspaceName={workspace.name} onClose={() => { setInviting(false); }} />
    </div>
  );
}
