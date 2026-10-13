import { useState } from "react";
import { UserPlus, Users } from "lucide-react";
import { useWorkspace } from "@/features/session/workspace";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useTeam } from "./api";
import { MemberList } from "./MemberList";
import { InviteLinkList } from "./InviteLinkList";
import { CreateInviteDialog } from "./CreateInviteDialog";
import styles from "./Team.module.css";

/** Who belongs to the workspace, and invite links for adding teammates. */
export function TeamSettings() {
  const workspace = useWorkspace();
  const team = useTeam();
  const [inviting, setInviting] = useState(false);

  if (team.isPending) return <LoadingState label="Loading your team" />;
  if (team.isError) return <ErrorState error={team.error} onRetry={() => void team.refetch()} />;

  const { members, invite_links: links, can_manage: canManage } = team.data;
  return (
    <div className={styles.sections}>
      <Panel
        title="Team"
        description={canManage ? "Invite teammates with a link and choose what each person can do." : "Only workspace owners can invite or manage teammates."}
        actions={
          canManage ? (
            <Button variant="primary" icon={<UserPlus size={16} aria-hidden />} onClick={() => { setInviting(true); }}>
              Invite teammate
            </Button>
          ) : null
        }
      >
        {members.length ? (
          <MemberList members={members} canManage={canManage} />
        ) : (
          <EmptyState icon={<Users size={20} aria-hidden />} title="No active members" description="Invite a teammate to share the inbox." />
        )}
      </Panel>

      {canManage ? (
        <Panel title="Open invite links" description="Each link works once and expires after 7 days. Revoke a link you shared by mistake.">
          <InviteLinkList links={links} />
        </Panel>
      ) : null}

      <CreateInviteDialog open={inviting} workspaceName={workspace.name} onClose={() => { setInviting(false); }} />
    </div>
  );
}
