import { useState } from "react";
import { Pause, Play, Rocket } from "lucide-react";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useWorkflowMutations, type WorkflowSummary } from "./api";
import type { MessageChannel } from "./definition";
import { channelList } from "./describe";

interface LifecycleControlsProps {
  workflow: WorkflowSummary;
  channels: MessageChannel[];
  dirty: boolean;
  /** Saves unsaved edits; resolves false when they could not be saved. */
  save: () => Promise<boolean>;
}

type Pending = "publish" | "resume" | null;

/** Publish, pause and resume. Publishing and resuming start live handling, so both ask first. */
export function LifecycleControls({ workflow, channels, dirty, save }: LifecycleControlsProps) {
  const { publish, pause, resume } = useWorkflowMutations();
  const toast = useToast();
  const [confirming, setConfirming] = useState<Pending>(null);
  const [saving, setSaving] = useState(false);
  const close = () => { setConfirming(null); };

  async function confirmPublish() {
    if (dirty) {
      setSaving(true);
      const saved = await save();
      setSaving(false);
      if (!saved) {
        close();
        return;
      }
    }
    publish.mutate(workflow.id, {
      onSuccess: () => { toast.success("Published"); },
      onError: (error) => { toast.error(publishError(error)); },
      onSettled: close,
    });
  }

  function confirmResume() {
    resume.mutate(workflow.id, { onSuccess: () => { toast.success("Resumed"); }, onError: (error) => { toast.error(errorText(error)); }, onSettled: close });
  }

  function pauseNow() {
    pause.mutate(workflow.id, {
      onSuccess: () => { toast.success("Paused. Messages that arrive while paused will not be processed."); },
      onError: (error) => { toast.error(errorText(error)); },
    });
  }

  const live = workflow.status !== "draft";
  return (
    <>
      {workflow.status === "active" ? (
        <Button icon={<Pause size={16} aria-hidden />} pending={pause.isPending} onClick={pauseNow}>
          Pause
        </Button>
      ) : null}
      {workflow.status === "paused" ? (
        <Button icon={<Play size={16} aria-hidden />} onClick={() => { setConfirming("resume"); }}>
          Resume
        </Button>
      ) : null}
      <Button variant="primary" icon={<Rocket size={16} aria-hidden />} onClick={() => { setConfirming("publish"); }}>
        {live ? "Publish changes" : "Publish"}
      </Button>

      <ConfirmDialog open={confirming === "publish"} title={live ? "Publish these changes?" : "Publish this automation?"} confirmLabel={dirty ? "Save and publish" : "Publish"} pending={saving || publish.isPending} onConfirm={() => void confirmPublish()} onClose={close}>
        <p>
          From now on, every new incoming message on {channelList(channels)} is checked against this rule and the matching actions run automatically. Messages that arrived before publishing are not processed.
        </p>
        {workflow.status === "active" ? <p>This version replaces the one running now.</p> : null}
        {workflow.status === "paused" ? <p>Publishing also resumes this automation.</p> : null}
        {dirty ? <p>Your unsaved changes are saved first.</p> : null}
      </ConfirmDialog>

      <ConfirmDialog open={confirming === "resume"} title="Resume this automation?" confirmLabel="Resume" pending={resume.isPending} onConfirm={confirmResume} onClose={close}>
        <p>
          From now on, every new incoming message on {channelList(channels)} is checked against this rule again and the matching actions run automatically. Messages that arrived while it was paused are not processed.
        </p>
      </ConfirmDialog>
    </>
  );
}

function publishError(error: unknown): string {
  if (error instanceof ApiError && error.status === 404) return "There are no saved changes to publish. Edit the rule and save it first.";
  return errorText(error);
}
