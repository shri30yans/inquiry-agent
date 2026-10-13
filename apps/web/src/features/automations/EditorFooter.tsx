import { Save } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import type { WorkflowSummary } from "./api";
import type { MessageChannel } from "./definition";
import { pluralize } from "./describe";
import { LifecycleControls } from "./LifecycleControls";
import { issueCount, type DraftIssues } from "./validation";
import styles from "./EditorFooter.module.css";

interface EditorFooterProps {
  workflow: WorkflowSummary | undefined;
  channels: MessageChannel[];
  dirty: boolean;
  issues: DraftIssues;
  saving: boolean;
  saveError: Error | null;
  save: () => Promise<boolean>;
}

/** Save state, what saving means for this automation, and its lifecycle actions. */
export function EditorFooter({ workflow, channels, dirty, issues, saving, saveError, save }: EditorFooterProps) {
  const problems = issueCount(issues);
  return (
    <div className={styles.footer}>
      <div className={styles.status}>
        <div aria-live="polite">
          {problems ? (
            <FormError>
              Fix {pluralize(problems, "problem")} marked above before saving.
            </FormError>
          ) : null}
          {saveError && !problems ? (
            <FormError>
              {errorText(saveError)}
            </FormError>
          ) : null}
          {!problems && !saveError && workflow ? <p className={styles.state}>{dirty ? "Unsaved changes" : "All changes saved"}</p> : null}
        </div>
        <p className={styles.hint}>{saveHint(workflow)}</p>
      </div>
      <div className={styles.actions}>
        <Button type="submit" variant={workflow ? "secondary" : "primary"} icon={<Save size={16} aria-hidden />} pending={saving} disabled={Boolean(workflow) && !dirty}>
          Save draft
        </Button>
        {workflow ? <LifecycleControls workflow={workflow} channels={channels} dirty={dirty} save={save} /> : null}
      </div>
    </div>
  );
}

function saveHint(workflow: WorkflowSummary | undefined): string {
  if (!workflow) return "Saving creates a draft. Nothing runs until you publish it.";
  if (workflow.status === "draft") return "Drafts never run. Publish when the rule is ready.";
  return "Saved changes stay a draft. The published version keeps handling messages until you publish again.";
}
