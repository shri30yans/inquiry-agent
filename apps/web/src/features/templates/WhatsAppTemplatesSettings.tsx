import { useState } from "react";
import { Link } from "react-router";
import { FileText, Plus } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { useChannelList } from "@/shared/api/channels";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { useWhatsAppTemplates, type WhatsAppTemplate } from "./api";
import { DeleteWhatsAppTemplateDialog } from "./DeleteWhatsAppTemplateDialog";
import { useCreateDialogParam } from "./useCreateDialogParam";
import { WhatsAppTemplateDialog } from "./WhatsAppTemplateDialog";
import { WhatsAppTemplateList } from "./WhatsAppTemplateList";

export function WhatsAppTemplatesSettings() {
  const { id, role } = useWorkspace();
  const path = useAccountPath();
  const manage = canManage(role);
  const templates = useWhatsAppTemplates();
  const channels = useChannelList(id);
  const accounts = channels.data?.filter((channel) => channel.channel === "whatsapp") ?? [];
  const [creating, setCreating] = useCreateDialogParam("new-whatsapp-template");
  const [deleting, setDeleting] = useState<WhatsAppTemplate | null>(null);
  const [editing, setEditing] = useState<WhatsAppTemplate | null>(null);
  const failed = templates.isError ? templates : channels.isError ? channels : null;
  const ready = templates.data && channels.data;

  const create =
    manage && accounts.length > 0 ? (
      <Button variant="default" onClick={() => { setCreating(true); }}>
        <Plus size={15} aria-hidden />
        Add template
      </Button>
    ) : null;

  return (
    <>
      <Card>
        <CardHeader className="flex-row flex-wrap items-start justify-between gap-3"><div className="grid gap-1"><CardTitle>WhatsApp templates</CardTitle><CardDescription>Add templates Meta has already approved for your WhatsApp numbers. Editing a template here changes only Inquiry’s local reference; it does not submit or update anything at Meta.</CardDescription></div>{templates.data?.length ? create : null}</CardHeader>
        <CardContent className="p-0">
        {failed ? (
          <ErrorState error={failed.error} onRetry={() => void failed.refetch()} />
        ) : !ready ? (
          <LoadingState label="Loading WhatsApp templates" />
        ) : templates.data.length > 0 ? (
          <WhatsAppTemplateList templates={templates.data} onEdit={manage ? setEditing : undefined} onDelete={manage ? setDeleting : undefined} />
        ) : accounts.length === 0 ? (
          <EmptyState
            icon={<FileText size={20} aria-hidden />}
            title="Connect a WhatsApp number first"
            description="Templates belong to a WhatsApp Business number. Connect one, then add the templates Meta approved for it."
            action={manage ? <Link to={path("channels")}>Go to Channels</Link> : null}
          />
        ) : (
          <EmptyState
            icon={<FileText size={20} aria-hidden />}
            title="No templates added yet"
            description={
              manage
                ? "Add a template Meta approved, with its exact name, locale and number of body variables."
                : "A workspace admin can add the templates Meta approved for your WhatsApp numbers."
            }
            action={create}
          />
        )}
        {!manage && templates.data?.length ? (
          <p className="border-t border-border px-5 py-3 text-sm text-muted-foreground max-sm:px-4">Only workspace admins and owners can add, edit or delete templates.</p>
        ) : null}
        </CardContent>
      </Card>
      {manage && creating && channels.data ? (
        <WhatsAppTemplateDialog accounts={accounts} onClose={() => { setCreating(false); }} />
      ) : null}
      {manage && editing && channels.data ? (
        <WhatsAppTemplateDialog accounts={accounts} template={editing} onClose={() => { setEditing(null); }} />
      ) : null}
      {deleting ? <DeleteWhatsAppTemplateDialog template={deleting} onClose={() => { setDeleting(null); }} /> : null}
    </>
  );
}
