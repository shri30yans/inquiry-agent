import { useState } from "react";
import { Mail, Plus } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { useEmailReplyTemplates, type EmailReplyTemplate } from "./api";
import { DeleteEmailReplyDialog } from "./DeleteEmailReplyDialog";
import { EmailReplyDialog } from "./EmailReplyDialog";
import { EmailReplyList } from "./EmailReplyList";
import { useCreateDialogParam } from "./useCreateDialogParam";

export function EmailRepliesSettings() {
  const { role } = useWorkspace();
  const manage = canManage(role);
  const replies = useEmailReplyTemplates();
  const [creating, setCreating] = useCreateDialogParam();
  const [editing, setEditing] = useState<EmailReplyTemplate | null>(null);
  const [deleting, setDeleting] = useState<EmailReplyTemplate | null>(null);
  const create = manage ? (
    <Button variant="default" onClick={() => { setCreating(true); }}>
      <Plus size={15} aria-hidden />
      New email reply
    </Button>
  ) : null;

  return (
    <>
      <Card>
        <CardHeader className="flex-row flex-wrap items-start justify-between gap-3"><div className="grid gap-1"><CardTitle>Email replies</CardTitle><CardDescription>Saved subject lines and reply text for common questions. Teammates insert a copy into an email reply and can edit it before sending.</CardDescription></div>{replies.data?.length ? create : null}</CardHeader>
        <CardContent className="p-0">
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
          <p className="border-t border-border px-5 py-3 text-sm text-muted-foreground max-sm:px-4">Only workspace admins and owners can add, edit or delete email replies.</p>
        ) : null}
        </CardContent>
      </Card>
      {manage && creating ? <EmailReplyDialog onClose={() => { setCreating(false); }} /> : null}
      {manage && editing ? <EmailReplyDialog reply={editing} onClose={() => { setEditing(null); }} /> : null}
      {deleting ? <DeleteEmailReplyDialog reply={deleting} onClose={() => { setDeleting(null); }} /> : null}
    </>
  );
}
