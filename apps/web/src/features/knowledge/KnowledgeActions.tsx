import { useState } from "react";
import { Archive, CopyPlus, Pencil, Send } from "lucide-react";
import { dateTime } from "@/shared/lib/format";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { Button } from "@/shared/ui/button";
import { toast } from "sonner";
import { useKnowledgeMutations, type KnowledgeItem } from "./api";
import type { FormTarget } from "./KnowledgeFormDialog";
import { canStartVersion, type VersionContext } from "./versions";

export function KnowledgeActions({ item, context, expired, onOpenForm }: { item: KnowledgeItem; context: VersionContext; expired: boolean; onOpenForm: (target: FormTarget) => void }) {
  const { publish, archive } = useKnowledgeMutations();
  const [confirming, setConfirming] = useState<"publish" | "archive" | null>(null);
  const versionable = canStartVersion(item, context);
  const mutation = confirming === "publish" ? publish : archive;
  async function confirm() {
    if (!confirming) return;
    try { await mutation.mutateAsync(item.id); toast.success(confirming === "publish" ? "Published" : "Archived"); setConfirming(null); }
    catch (error) { toast.error(error instanceof Error ? error.message : `Could not ${confirming} this fact.`); }
  }
  return <div className="flex flex-wrap items-start gap-2 sm:w-36 sm:justify-end">
    {item.status === "draft" ? <><Button size="sm" variant="outline" onClick={() => { onOpenForm({ mode: "edit", item }); }}><Pencil size={15} aria-hidden />Edit</Button><Button size="sm" disabled={expired} onClick={() => { setConfirming("publish"); }}><Send size={15} aria-hidden />Publish</Button>{expired ? <p className="w-full text-xs text-muted-foreground">Update expiry before publishing.</p> : null}</> : null}
    {item.status !== "draft" && versionable ? <Button size="sm" variant="outline" onClick={() => { onOpenForm({ mode: "version", item }); }}><CopyPlus size={15} aria-hidden />New version</Button> : null}
    {item.status === "published" && !versionable ? <p className="w-full text-xs text-muted-foreground">A newer version already exists.</p> : null}
    {item.status !== "archived" ? <Button size="sm" variant="ghost" onClick={() => { setConfirming("archive"); }}><Archive size={15} aria-hidden />Archive</Button> : null}
    <AlertDialog open={confirming !== null} onOpenChange={(open) => { if (!open && !mutation.isPending) setConfirming(null); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>{confirming === "publish" ? `Publish “${item.title}”?` : `Archive “${item.title}”?`}</AlertDialogTitle><AlertDialogDescription>{confirming === "publish" ? <>The reply assistant may cite this fact in new drafts{item.expires_at ? ` until ${dateTime(item.expires_at)}` : ""}.{context.published ? ` It replaces published version v${context.published.version}, which will be archived.` : ""}</> : item.status === "published" ? "The assistant stops citing this fact in new drafts. Archived facts stay in the library." : "This draft will no longer be editable or publishable. Archived facts stay in the library."}</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={mutation.isPending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={mutation.isPending} onClick={(event) => { event.preventDefault(); void confirm(); }}>{mutation.isPending ? "Saving…" : confirming === "publish" ? "Publish" : "Archive"}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  </div>;
}
