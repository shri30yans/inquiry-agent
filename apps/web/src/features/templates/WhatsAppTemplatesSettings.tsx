import { useState } from "react";
import { Link } from "react-router";
import { FileText, Plus } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useChannels } from "@/features/channels/api";
import { canManage } from "@/features/session/api";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { useWhatsAppTemplates, type WhatsAppTemplate } from "./api";
import { DeleteWhatsAppTemplateDialog } from "./DeleteWhatsAppTemplateDialog";
import { useCreateDialogParam } from "./useCreateDialogParam";
import { WhatsAppTemplateDialog } from "./WhatsAppTemplateDialog";
import { WhatsAppTemplateList } from "./WhatsAppTemplateList";
import styles from "./TemplateList.module.css";

export function WhatsAppTemplatesSettings() {
  const { role } = useWorkspace();
  const path = useWorkspacePath();
  const manage = canManage(role);
  const templates = useWhatsAppTemplates();
  const channels = useChannels();
  const accounts = channels.data?.filter((channel) => channel.channel === "whatsapp") ?? [];
  const [creating, setCreating] = useCreateDialogParam("new-whatsapp-template");
  const [deleting, setDeleting] = useState<WhatsAppTemplate | null>(null);
  const [editing, setEditing] = useState<WhatsAppTemplate | null>(null);
  const failed = templates.isError ? templates : channels.isError ? channels : null;
  const ready = templates.data && channels.data;

  const create =
    manage && accounts.length > 0 ? (
      <Button variant="primary" icon={<Plus size={15} aria-hidden />} onClick={() => { setCreating(true); }}>
        Add template
      </Button>
    ) : null;

  return (
    <>
      <Panel
        title="WhatsApp templates"
        description="Add templates Meta has already approved for your WhatsApp numbers. Editing a template here changes only Inquiry’s local reference; it does not submit or update anything at Meta."
        actions={templates.data?.length ? create : null}
      >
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
            action={manage ? <Link to={path("settings", "channels")}>Go to Channels</Link> : null}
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
          <p className={styles.note}>Only workspace admins and owners can add, edit or delete templates.</p>
        ) : null}
      </Panel>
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
