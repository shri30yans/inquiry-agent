import { useId, useMemo, useReducer, useState, type SubmitEvent } from "react";
import { Panel } from "@/shared/ui/Page";
import { Button } from "@/shared/ui/Button";
import { NEW_WORKFLOW_ID, type WorkflowSummary } from "./api";
import { draftReducer, type AutomationDraft } from "./draftReducer";
import { DetailsFields } from "./DetailsFields";
import { EditorFooter } from "./EditorFooter";
import { FlowMap, type RulePart } from "./FlowMap";
import { LimitationsNotice } from "./LimitationsNotice";
import { RuleEditor } from "./RuleEditor";
import { SimulationPanel } from "./SimulationPanel";
import { useConnectedChannels } from "./useConnectedChannels";
import { usePersistDraft } from "./usePersistDraft";
import { useTeammates } from "./useTeammates";
import { hasIssues, validateDraft, type DraftIssues } from "./validation";
import { workflowStatusLabels } from "./describe";
import styles from "./AutomationEditor.module.css";

interface AutomationEditorProps {
  /** The saved automation; absent while creating one. */
  workflow?: WorkflowSummary;
  initial: AutomationDraft;
  limitations?: string[];
  onStartOver?: () => void;
}

/** Brings an editor section into view and moves keyboard focus to it. */
function focusSection(id: string) {
  const section = document.getElementById(id);
  if (!section) return;
  section.scrollIntoView({ behavior: "smooth", block: "start" });
  section.focus({ preventScroll: true });
}

const NO_ISSUES: DraftIssues = { conditions: {}, actions: {} };

/** Edits an automation's name and rule, tests it, and saves it as a draft. */
export function AutomationEditor({ workflow, initial, limitations = [], onStartOver }: AutomationEditorProps) {
  const [draft, dispatch] = useReducer(draftReducer, initial);
  const [baseline, setBaseline] = useState(initial);
  const [checked, setChecked] = useState(false);
  const teammates = useTeammates();
  const { connected } = useConnectedChannels();
  const persist = usePersistDraft(workflow);
  const idBase = useId();
  const sectionId = (part: RulePart) => `${idBase}-${part}`;
  const issues = useMemo(() => validateDraft(draft, teammates.memberIds), [draft, teammates.memberIds]);
  const dirty = useMemo(() => JSON.stringify(draft) !== JSON.stringify(baseline), [draft, baseline]);

  async function save(): Promise<boolean> {
    setChecked(true);
    if (hasIssues(issues)) return false;
    const saved = await persist.save(draft);
    if (saved) setBaseline(draft);
    return saved;
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    void save();
  }

  const shown = checked ? issues : NO_ISSUES;
  return (
    <div className={styles.editor}>
      <form className={styles.form} onSubmit={submit} noValidate aria-label={workflow ? `Edit ${workflow.name}` : "New automation"}>
        <Panel
          title={workflow ? workflow.name : "New automation"}
          description={workflow ? `${workflowStatusLabels[workflow.status]} · latest saved version ${workflow.version}` : "Review the draft, test it, then save. Nothing runs until you publish."}
          actions={onStartOver ? <Button size="sm" variant="ghost" onClick={onStartOver}>Start over</Button> : null}
        >
          <DetailsFields draft={draft} issues={shown} dispatch={dispatch} />
          {limitations.length ? <LimitationsNotice items={limitations} /> : null}
        </Panel>
        <Panel title="Rule map" description="Select a step to jump to its settings.">
          <FlowMap definition={draft.definition} nameOf={teammates.nameOf} onSelect={(part) => { focusSection(sectionId(part)); }} />
        </Panel>
        <Panel title="Rule">
          <RuleEditor definition={draft.definition} connected={connected} members={teammates.members} issues={shown} dispatch={dispatch} sectionId={sectionId} />
        </Panel>
        <EditorFooter workflow={workflow} channels={draft.definition.trigger.channels} dirty={dirty} issues={shown} saving={persist.pending} saveError={persist.error} save={save} />
      </form>
      <SimulationPanel workflowId={workflow?.id ?? NEW_WORKFLOW_ID} definition={draft.definition} nameOf={teammates.nameOf} />
    </div>
  );
}
