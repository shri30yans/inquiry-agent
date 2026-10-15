import { useState } from "react";
import { Mail, Plus } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { useEmailReplyTemplates, type EmailReplyTemplate } from "./api";
import { DeleteEmailReplyDialog } from "./DeleteEmailReplyDialog";
import { EmailReplyDialog } from "./EmailReplyDialog";
import { EmailReplyList } from "./EmailReplyList";
import { useCreateDialogParam } from "./useCreateDialogParam";
import styles from "./TemplateList.module.css";

export function EmailRepliesSettings() {
  const { role } = useWorkspace();
  const manage = canManage(role);
  const replies = useEmailReplyTemplates();
  const [creating, setCreating] = useCreateDialogParam();
  const [editing, setEditing] = useState<EmailReplyTemplate | null>(null);
  const [deleting, setDeleting] = useState<EmailReplyTemplate | null>(null);
  const create = manage ? (
    <Button variant="primary" icon={<Plus size={15} aria-hidden />} onClick={() => { setCreating(true); }}>
      New email reply
    </Button>
  ) : null;

  return (
    <>
      <Panel
        title="Email replies"
        description="Saved subject lines and reply text for common questions. Teammates insert a copy into an email reply and can edit it before sending."
        actions={replies.data?.length ? create : null}
      >
        {replies.isPending ? <LoadingState label="Loading email replies" /> : null}
        {replies.isError ? <ErrorState error={replies.error} onRetry={() => void replies.refetch()} /> : null}
        {replies.data?.length === 0 ? (
          <EmptyState
            icon={<Mail size={20} aria-hidden />}
            title="No saved email replies yet"
            description={
              manage
                ? "Save answers you send often, like pricing or opening hours, so the team can reuse them."
                : "A workspace admin can save answers the team sends often."
            }
            action={create}
          />
        ) : null}
        {replies.data?.length ? (
          <EmailReplyList replies={replies.data} onEdit={manage ? setEditing : undefined} onDelete={manage ? setDeleting : undefined} />
        ) : null}
        {!manage && replies.data?.length ? (
          <p className={styles.note}>Only workspace admins and owners can add, edit or delete email replies.</p>
        ) : null}
      </Panel>
      {manage && creating ? <EmailReplyDialog onClose={() => { setCreating(false); }} /> : null}
      {manage && editing ? <EmailReplyDialog reply={editing} onClose={() => { setEditing(null); }} /> : null}
      {deleting ? <DeleteEmailReplyDialog reply={deleting} onClose={() => { setDeleting(null); }} /> : null}
    </>
  );
}
