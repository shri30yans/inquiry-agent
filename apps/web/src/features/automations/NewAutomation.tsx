import { useState } from "react";
import { EmptyState } from "@/shared/ui/States";
import { AutomationEditor } from "./AutomationEditor";
import type { AutomationDraft } from "./draftReducer";
import { StartChooser } from "./StartChooser";

export interface StartingPoint {
  draft: AutomationDraft;
  /** Requirements from a described goal that the engine cannot fulfil. */
  limitations: string[];
}

/** Creating an automation starts from a description, a recipe or a blank rule, then continues in the editor. */
export function NewAutomation({ canManage }: { canManage: boolean }) {
  const [start, setStart] = useState<StartingPoint | null>(null);
  if (!canManage) {
    return <EmptyState title="Only admins can create automations" description="Ask a workspace owner or admin to create the rule you need." />;
  }
  if (!start) return <StartChooser onStart={setStart} />;
  return <AutomationEditor initial={start.draft} limitations={start.limitations} onStartOver={() => { setStart(null); }} />;
}
