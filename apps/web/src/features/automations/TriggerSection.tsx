import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Checkbox } from "@/shared/ui/checkbox";
import { Label } from "@/shared/ui/label";
import { MESSAGE_CHANNELS, type MessageChannel } from "./definition";
import { channelLabels } from "./describe";
import type { DraftChange } from "./draftReducer";
import { RuleSection } from "./RuleSection";

interface TriggerSectionProps {
  channels: MessageChannel[];
  connected: MessageChannel[];
  error: string | undefined;
  dispatch: (change: DraftChange) => void;
  id: string;
}

export function TriggerSection({ channels, connected, error, dispatch, id }: TriggerSectionProps) {
  const path = useAccountPath();
  const unconnected = channels.filter((channel) => !connected.includes(channel));
  return (
    <RuleSection id={id} step="1" title="When a new message arrives" description="The message rule checks each new incoming customer message on these channels.">
      <fieldset className="flex flex-wrap gap-4">
        <legend className="sr-only">Channels</legend>
        {MESSAGE_CHANNELS.map((channel) => (
          <label key={channel} className="flex items-start gap-2 rounded-md border border-border p-3"><Checkbox id={`rule-channel-${channel}`} checked={channels.includes(channel)} onCheckedChange={() => { dispatch({ type: "toggleChannel", channel }); }} /><span className="grid gap-1 text-sm"><Label htmlFor={`rule-channel-${channel}`}>{channelLabels[channel]}</Label>{connected.includes(channel) ? null : <span className="text-xs text-muted-foreground">Not connected</span>}</span></label>
        ))}
      </fieldset>
      {error ? (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      ) : null}
      {unconnected.length ? (
        <p className="rounded-md bg-muted p-3 text-sm text-muted-foreground">
          You can save this draft, but publishing needs {unconnected.map((channel) => channelLabels[channel]).join(" and ")} connected and verified.{" "}
          <Link to={path("channels")}>Manage channels</Link>
        </p>
      ) : null}
    </RuleSection>
  );
}
