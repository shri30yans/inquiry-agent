import { useState } from "react";
import { Pause, Play, Rocket } from "lucide-react";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/button";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/shared/ui/alert-dialog";
import { toast } from "sonner";
import { useWorkflowMutations, type WorkflowSummary } from "./api";
import type { MessageChannel } from "./definition";
import { channelList } from "./describe";

export function LifecycleControls({ workflow, channels, dirty, save }: { workflow: WorkflowSummary; channels: MessageChannel[]; dirty: boolean; save: () => Promise<boolean> }) {
  const { publish, pause, resume } = useWorkflowMutations();
  const [confirming, setConfirming] = useState<"publish" | "resume" | null>(null);
  const [saving, setSaving] = useState(false);
  const live = workflow.status !== "draft";
  async function confirm() {
    try {
      if (confirming === "publish") {
        if (dirty) { setSaving(true); const saved = await save(); setSaving(false); if (!saved) { setConfirming(null); return; } }
        await publish.mutateAsync(workflow.id); toast.success("Published");
      } else if (confirming === "resume") { await resume.mutateAsync(workflow.id); toast.success("Resumed"); }
    } catch (error) { toast.error(confirming === "publish" ? publishError(error) : error instanceof Error ? error.message : "Could not update this rule."); }
    finally { setSaving(false); setConfirming(null); }
  }
  async function pauseNow() { try { await pause.mutateAsync(workflow.id); toast.success("Paused. Messages received while paused will not be processed."); } catch (error) { toast.error(error instanceof Error ? error.message : "Could not pause this rule."); } }
  const pending = saving || publish.isPending || resume.isPending;
  return <>
    {workflow.status === "active" ? <Button type="button" variant="outline" disabled={pause.isPending} onClick={() => { void pauseNow(); }}><Pause size={16} aria-hidden />{pause.isPending ? "Pausing…" : "Pause"}</Button> : null}
    {workflow.status === "paused" ? <Button type="button" variant="outline" onClick={() => { setConfirming("resume"); }}><Play size={16} aria-hidden />Resume</Button> : null}
    <Button type="button" onClick={() => { setConfirming("publish"); }}><Rocket size={16} aria-hidden />{live ? "Publish changes" : "Publish"}</Button>
    <AlertDialog open={confirming !== null} onOpenChange={(open) => { if (!open && !pending) setConfirming(null); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>{confirming === "publish" ? (live ? "Publish these changes?" : "Publish this message rule?") : "Resume this message rule?"}</AlertDialogTitle><AlertDialogDescription>{confirming === "publish" ? <>From now on, every new incoming message on {channelList(channels)} is checked and matching actions run automatically. Earlier messages are not processed. {workflow.status === "active" ? "This version replaces the one running now. " : ""}{workflow.status === "paused" ? "Publishing also resumes this rule. " : ""}{dirty ? "Your unsaved changes are saved first." : ""}</> : <>New incoming messages on {channelList(channels)} will be checked again. Messages received while paused are not processed.</>}</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel disabled={pending}>Cancel</AlertDialogCancel><AlertDialogAction disabled={pending} onClick={(event) => { event.preventDefault(); void confirm(); }}>{pending ? "Working…" : confirming === "publish" ? dirty ? "Save and publish" : "Publish" : "Resume"}</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  </>;
}
function publishError(error: unknown): string { if (error instanceof ApiError && error.status === 404) return "There are no saved changes to publish. Edit and save the rule first."; return error instanceof Error ? error.message : "Could not publish this rule."; }
