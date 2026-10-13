import { useState } from "react";
import { Archive, CopyPlus, Pencil, Send } from "lucide-react";
import { dateTime } from "@/shared/lib/format";
import { Button } from "@/shared/ui/Button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useKnowledgeMutations, type KnowledgeItem } from "./api";
import type { FormTarget } from "./KnowledgeFormDialog";
import { canStartVersion, type VersionContext } from "./versions";
import styles from "./KnowledgeActions.module.css";

interface KnowledgeActionsProps {
  item: KnowledgeItem;
  context: VersionContext;
  expired: boolean;
  onOpenForm: (target: FormTarget) => void;
}

/** Edit, publish, archive and versioning for one item, following its lifecycle. */
export function KnowledgeActions({ item, context, expired, onOpenForm }: KnowledgeActionsProps) {
  const { publish, archive } = useKnowledgeMutations();
  const toast = useToast();
  const [confirming, setConfirming] = useState<"publish" | "archive" | null>(null);
  const close = () => { setConfirming(null); };
  const versionable = canStartVersion(item, context);

  function run(mutation: typeof publish | typeof archive, done: string) {
    mutation.mutate(item.id, { onSuccess: () => { toast.success(done); }, onError: (error) => { toast.error(errorText(error)); }, onSettled: close });
  }

  return (
    <div className={styles.actions}>
      {item.status === "draft" ? (
        <>
          <Button size="sm" icon={<Pencil size={15} aria-hidden />} onClick={() => { onOpenForm({ mode: "edit", item }); }}>
            Edit
          </Button>
          <Button size="sm" variant="primary" icon={<Send size={15} aria-hidden />} disabled={expired} onClick={() => { setConfirming("publish"); }}>
            Publish
          </Button>
          {expired ? <p className={styles.hint}>Expired. Edit the expiry date to publish.</p> : null}
        </>
      ) : null}
      {item.status !== "draft" && versionable ? (
        <Button size="sm" icon={<CopyPlus size={15} aria-hidden />} onClick={() => { onOpenForm({ mode: "version", item }); }}>
          New version
        </Button>
      ) : null}
      {item.status === "published" && !versionable ? <p className={styles.hint}>A newer version already exists.</p> : null}
      {item.status !== "archived" ? (
        <Button size="sm" variant="ghost" icon={<Archive size={15} aria-hidden />} onClick={() => { setConfirming("archive"); }}>
          Archive
        </Button>
      ) : null}

      <ConfirmDialog open={confirming === "publish"} title={`Publish “${item.title}”?`} confirmLabel="Publish" pending={publish.isPending} onConfirm={() => { run(publish, "Published"); }} onClose={close}>
        <p>The reply assistant may cite this fact in new reply drafts{item.expires_at ? ` until ${dateTime(item.expires_at)}` : ""}.</p>
        {context.published ? <p>It replaces published version v{context.published.version}, which will be archived.</p> : null}
      </ConfirmDialog>
      <ConfirmDialog open={confirming === "archive"} title={`Archive “${item.title}”?`} confirmLabel="Archive" tone="danger" pending={archive.isPending} onConfirm={() => { run(archive, "Archived"); }} onClose={close}>
        <p>
          {item.status === "published"
            ? "The reply assistant stops citing this fact in new reply drafts."
            : "This draft will no longer be editable or publishable."} Archived facts stay in the library.
        </p>
      </ConfirmDialog>
    </div>
  );
}
