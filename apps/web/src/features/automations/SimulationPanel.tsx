import { useState, type SubmitEvent } from "react";
import { FlaskConical } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { SelectField, TextAreaField, TextField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { Panel } from "@/shared/ui/Page";
import { errorText } from "@/shared/ui/States";
import { useSimulateWorkflow, type Evaluation } from "./api";
import { MESSAGE_CHANNELS, type DraftDefinition, type MessageChannel } from "./definition";
import { channelLabels, type NameOf } from "./describe";
import { SimulationResult } from "./SimulationResult";
import styles from "./SimulationPanel.module.css";

interface SimulationPanelProps {
  /** The saved automation, or NEW_WORKFLOW_ID before it is saved. */
  workflowId: string;
  definition: DraftDefinition;
  nameOf: NameOf;
}

interface Outcome {
  evaluation: Evaluation;
  channel: MessageChannel;
  /** The rule as tested, to tell when the result is out of date. */
  tested: string;
}

/** Runs the rule as currently edited against a sample message. Nothing is changed by a test. */
export function SimulationPanel({ workflowId, definition, nameOf }: SimulationPanelProps) {
  const simulate = useSimulateWorkflow(workflowId);
  const [channel, setChannel] = useState<MessageChannel>(definition.trigger.channels[0] ?? "email");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [outcome, setOutcome] = useState<Outcome>();
  const current = JSON.stringify(definition);

  function submit(event: SubmitEvent) {
    event.preventDefault();
    simulate.mutate(
      { definition, input: { channel, subject: channel === "email" ? subject : "", body } },
      { onSuccess: (evaluation) => { setOutcome({ evaluation, channel, tested: current }); } },
    );
  }

  return (
    <Panel title="Test with a sample message" description="See what this rule would do with a message, including unsaved changes. Testing changes nothing in your workspace.">
      <form className={styles.form} onSubmit={submit}>
        <div className={styles.row}>
          <SelectField label="Channel" value={channel} onChange={(event) => { setChannel(event.target.value as MessageChannel); }}>
            {MESSAGE_CHANNELS.map((option) => (
              <option key={option} value={option}>
                {channelLabels[option]}
              </option>
            ))}
          </SelectField>
          {channel === "email" ? <TextField label="Subject" value={subject} onChange={(event) => { setSubject(event.target.value); }} placeholder="Question about my invoice" /> : null}
        </div>
        <TextAreaField label="Message" rows={3} value={body} onChange={(event) => { setBody(event.target.value); }} placeholder="Hi, I was charged twice this month and need a refund." />
        <div>
          <Button type="submit" icon={<FlaskConical size={16} aria-hidden />} pending={simulate.isPending}>
            Run test
          </Button>
        </div>
      </form>
      <div className={styles.result} aria-live="polite">
        {simulate.isError ? (
          <FormError>
            {errorText(simulate.error)}
          </FormError>
        ) : null}
        {outcome && !simulate.isError ? <SimulationResult evaluation={outcome.evaluation} channel={outcome.channel} channelMatched={definition.trigger.channels.includes(outcome.channel)} stale={outcome.tested !== current} nameOf={nameOf} /> : null}
      </div>
    </Panel>
  );
}
