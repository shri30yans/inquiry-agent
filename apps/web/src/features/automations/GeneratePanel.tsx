import { useState, type SubmitEvent } from "react";
import { Sparkles } from "lucide-react";
import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { CheckboxField, TextAreaField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { Panel } from "@/shared/ui/Page";
import { errorText } from "@/shared/ui/States";
import { useGenerateWorkflow } from "./api";
import { LIMITS, MESSAGE_CHANNELS, toDraftDefinition, type MessageChannel } from "./definition";
import { channelLabels } from "./describe";
import type { StartingPoint } from "./NewAutomation";
import styles from "./GeneratePanel.module.css";

interface GeneratePanelProps {
  connected: MessageChannel[];
  onGenerated: (start: StartingPoint) => void;
}

/** Turns a plain-language goal into an editable, validated draft. It never saves or publishes. */
export function GeneratePanel({ connected, onGenerated }: GeneratePanelProps) {
  const generate = useGenerateWorkflow();
  const path = useWorkspacePath();
  const [goal, setGoal] = useState("");
  const [excluded, setExcluded] = useState<MessageChannel[]>([]);
  const [problem, setProblem] = useState<string>();
  const channels = connected.filter((channel) => !excluded.includes(channel));
  const unavailable = generate.error instanceof ApiError && generate.error.status === 503;

  function submit(event: SubmitEvent) {
    event.preventDefault();
    const trimmed = goal.trim();
    const invalid = goalProblem(trimmed, channels);
    setProblem(invalid);
    if (invalid) return;
    generate.mutate(
      { goal: trimmed, channels },
      { onSuccess: (result) => { onGenerated({ draft: { name: result.name, description: result.description, definition: toDraftDefinition(result.definition) }, limitations: result.limitations }); } },
    );
  }

  return (
    <Panel title="Describe what you want" description="Say what should happen to incoming messages. You get an editable draft to review, test and save. Nothing runs until you publish it.">
      <form className={styles.form} onSubmit={submit} noValidate>
        <TextAreaField
          label="What should this automation do?"
          value={goal}
          maxLength={LIMITS.goal}
          rows={3}
          placeholder="When someone asks about pricing, create a lead and assign it to Sam. Escalate anything mentioning a complaint."
          onChange={(event) => { setGoal(event.target.value); }}
          error={problem}
          hint={`${goal.length} / ${LIMITS.goal} characters`}
        />
        {connected.length ? (
          <fieldset className={styles.channels}>
            <legend className={styles.legend}>Run on</legend>
            {MESSAGE_CHANNELS.filter((channel) => connected.includes(channel)).map((channel) => (
              <CheckboxField
                key={channel}
                label={channelLabels[channel]}
                checked={!excluded.includes(channel)}
                onChange={() => { setExcluded((current) => (current.includes(channel) ? current.filter((item) => item !== channel) : [...current, channel])); }}
              />
            ))}
          </fieldset>
        ) : (
          <p className={styles.note}>
            Drafting needs a connected channel. <Link to={path("settings", "channels")}>Connect email or WhatsApp</Link>, or build the rule yourself below.
          </p>
        )}
        {unavailable ? (
          <p className={styles.unavailable} role="alert">
            Drafting from a description is not available: this Inquiry server has no AI provider configured. Ask whoever runs your Inquiry server to add one, or build the rule yourself below.
          </p>
        ) : null}
        {generate.isError && !unavailable ? (
          <FormError>
            {errorText(generate.error)}
          </FormError>
        ) : null}
        <div className={styles.actions}>
          <Button type="submit" variant="primary" icon={<Sparkles size={16} aria-hidden />} pending={generate.isPending} disabled={connected.length === 0}>
            {generate.isPending ? "Drafting…" : "Draft automation"}
          </Button>
        </div>
        <p className={styles.note}>
          Your description and your active teammates’ names are sent to the configured AI provider so it can choose assignees. Conversations, customer details, teammate emails and internal IDs are not sent.
        </p>
      </form>
    </Panel>
  );
}

function goalProblem(goal: string, channels: MessageChannel[]): string | undefined {
  if (!goal) return "Describe what the automation should do.";
  if (channels.length === 0) return "Choose at least one channel.";
  return undefined;
}
