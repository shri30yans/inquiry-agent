import { Save } from "lucide-react";
import { Button } from "@/shared/ui/button";
import type { WorkflowSummary } from "./api";
import type { MessageChannel } from "./definition";
import { pluralize } from "./describe";
import { LifecycleControls } from "./LifecycleControls";
import { issueCount, type DraftIssues } from "./validation";

export function EditorFooter({ workflow, channels, dirty, issues, saving, saveError, save }: { workflow: WorkflowSummary | undefined; channels: MessageChannel[]; dirty: boolean; issues: DraftIssues; saving: boolean; saveError: Error | null; save: () => Promise<boolean> }) {
  const problems = issueCount(issues);
  return <div className="sticky bottom-0 z-10 grid gap-3 border-t border-border bg-background/95 py-4 backdrop-blur sm:flex sm:items-center sm:justify-between">
    <div className="grid gap-1" aria-live="polite">{problems ? <p role="alert" className="text-sm text-destructive">Fix {pluralize(problems, "problem")} marked above before saving.</p> : null}{saveError && !problems ? <p role="alert" className="text-sm text-destructive">{saveError.message || "Could not save the draft."}</p> : null}{!problems && !saveError && workflow ? <p className="text-sm font-medium">{dirty ? "Unsaved changes" : "All changes saved"}</p> : null}<p className="text-xs text-muted-foreground">{saveHint(workflow)}</p></div>
    <div className="flex flex-wrap gap-2"><Button type="submit" variant={workflow ? "secondary" : "default"} disabled={saving || (Boolean(workflow) && !dirty)}><Save size={16} aria-hidden />{saving ? "Saving…" : "Save draft"}</Button>{workflow ? <LifecycleControls workflow={workflow} channels={channels} dirty={dirty} save={save} /> : null}</div>
  </div>;
}
function saveHint(workflow: WorkflowSummary | undefined): string { if (!workflow) return "Saving creates a draft. Nothing runs until you publish it."; if (workflow.status === "draft") return "Drafts never run. Publish when the rule is ready."; return "Saved changes stay a draft. The published version keeps handling messages until you publish again."; }
