import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { CheckboxField } from "@/shared/ui/Field";
import { MESSAGE_CHANNELS, type MessageChannel } from "./definition";
import { channelLabels } from "./describe";
import type { DraftChange } from "./draftReducer";
import { RuleSection } from "./RuleSection";
import styles from "./EditorParts.module.css";

interface TriggerSectionProps {
  channels: MessageChannel[];
  connected: MessageChannel[];
  error: string | undefined;
  dispatch: (change: DraftChange) => void;
  id: string;
}

export function TriggerSection({ channels, connected, error, dispatch, id }: TriggerSectionProps) {
  const path = useWorkspacePath();
  const unconnected = channels.filter((channel) => !connected.includes(channel));
  return (
    <RuleSection id={id} step="1" title="When a new message arrives" description="The automation checks each new incoming customer message on these channels.">
      <fieldset className={styles.inline}>
        <legend className="visually-hidden">Channels</legend>
        {MESSAGE_CHANNELS.map((channel) => (
          <CheckboxField
            key={channel}
            label={channelLabels[channel]}
            hint={connected.includes(channel) ? undefined : "Not connected"}
            checked={channels.includes(channel)}
            onChange={() => { dispatch({ type: "toggleChannel", channel }); }}
          />
        ))}
      </fieldset>
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}
      {unconnected.length ? (
        <p className={styles.warning}>
          You can save this draft, but publishing needs {unconnected.map((channel) => channelLabels[channel]).join(" and ")} connected and verified.{" "}
          <Link to={path("settings", "channels")}>Manage channels</Link>
        </p>
      ) : null}
    </RuleSection>
  );
}
