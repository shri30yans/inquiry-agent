import { useId, useMemo, useReducer, useState, type SubmitEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Button } from "@/shared/ui/button";
import { Form } from "@/shared/ui/form";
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
import { automationDetailsSchema, hasIssues, validateDraft, type AutomationDetails, type DraftIssues } from "./validation";
import { workflowStatusLabels } from "./describe";

interface AutomationEditorProps {
  /** The saved message rule; absent while creating one. */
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

/** Edits a message rule's name and rule, tests it, and saves it as a draft. */
export function AutomationEditor({ workflow, initial, limitations = [], onStartOver }: AutomationEditorProps) {
  const [draft, dispatch] = useReducer(draftReducer, initial);
  const [baseline, setBaseline] = useState(initial);
  const [checked, setChecked] = useState(false);
  const teammates = useTeammates();
  const { connected } = useConnectedChannels();
  const persist = usePersistDraft(workflow);
  const details = useForm<AutomationDetails>({ resolver: zodResolver(automationDetailsSchema), defaultValues: { name: initial.name, description: initial.description } });
  const idBase = useId();
  const sectionId = (part: RulePart) => `${idBase}-${part}`;
  const issues = useMemo(() => validateDraft(draft, teammates.memberIds), [draft, teammates.memberIds]);
  const dirty = useMemo(() => JSON.stringify(draft) !== JSON.stringify(baseline), [draft, baseline]);

  async function save(): Promise<boolean> {
    setChecked(true);
    const detailsValid = await details.trigger();
    if (!detailsValid || hasIssues(issues)) return false;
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
    <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(19rem,0.8fr)]">
      <Form {...details}><form className="grid min-w-0 gap-4" onSubmit={submit} noValidate aria-label={workflow ? `Edit ${workflow.name}` : "New message rule"}>
        <Card><CardHeader className="flex flex-wrap items-start justify-between gap-4"><div><CardTitle>{workflow ? workflow.name : "New message rule"}</CardTitle><CardDescription>{workflow ? `${workflowStatusLabels[workflow.status]} · latest saved version ${workflow.version}` : "Review the draft, test it, then save. Nothing runs until you publish."}</CardDescription></div>{onStartOver ? <Button type="button" size="sm" variant="ghost" onClick={onStartOver}>Start over</Button> : null}</CardHeader><CardContent>
          <DetailsFields control={details.control} dispatch={dispatch} />
          {limitations.length ? <LimitationsNotice items={limitations} /> : null}
        </CardContent></Card>
        <Card><CardHeader><CardTitle>Rule map</CardTitle><CardDescription>Select a step to jump to its settings.</CardDescription></CardHeader><CardContent>
          <FlowMap definition={draft.definition} nameOf={teammates.nameOf} onSelect={(part) => { focusSection(sectionId(part)); }} />
        </CardContent></Card>
        <Card><CardHeader><CardTitle>Rule</CardTitle></CardHeader><CardContent>
          <RuleEditor definition={draft.definition} connected={connected} members={teammates.members} issues={shown} dispatch={dispatch} sectionId={sectionId} />
        </CardContent></Card>
        <EditorFooter workflow={workflow} channels={draft.definition.trigger.channels} dirty={dirty} issues={shown} saving={persist.pending} saveError={persist.error} save={save} />
      </form></Form>
      <SimulationPanel workflowId={workflow?.id ?? NEW_WORKFLOW_ID} definition={draft.definition} nameOf={teammates.nameOf} />
    </div>
  );
}
