import type { ReactNode } from "react";
import { Check, X } from "lucide-react";
import type { Action, DraftDefinition } from "./definition";
import { channelList, describeAction, describeCondition, matchModeLabels, type NameOf } from "./describe";

export type RulePart = "trigger" | "conditions" | "then" | "else";

interface FlowMapProps {
  definition: DraftDefinition;
  nameOf: NameOf;
  /** When given, each step becomes a button that moves to its settings. */
  onSelect?: (part: RulePart) => void;
}

/** A readable picture of the rule: trigger, check, and the two outcomes. */
export function FlowMap({ definition, nameOf, onSelect }: FlowMapProps) {
  const { conditions, actions, else_actions: elseActions } = definition;
  return (
    <figure className="grid gap-3" aria-label="Rule map">
      <Node part="trigger" kind="Trigger" title="New incoming message" onSelect={onSelect}>
        {channelList(definition.trigger.channels)}
      </Node>
      <div className="mx-auto h-4 w-px bg-border" aria-hidden />
      <Node part="conditions" kind="Check" title={conditions.length ? `Matches ${matchModeLabels[definition.match_mode]}` : "Every message matches"} onSelect={onSelect}>
        {conditions.length ? (
          <ul className="mt-2 grid gap-1 text-sm text-muted-foreground">
            {conditions.map((condition) => (
              <li key={condition.key}>{condition.value.trim() ? describeCondition(condition) : "Condition without text"}</li>
            ))}
          </ul>
        ) : (
          "No conditions"
        )}
      </Node>
      <div className="grid gap-4 md:grid-cols-2">
        <div className="grid content-start gap-2 rounded-lg border border-border p-3">
          <span className="flex items-center gap-1 text-xs font-semibold text-primary">
            <Check size={14} aria-hidden /> Match
          </span>
          <Node part="then" kind="Then" title="Run in order" onSelect={onSelect}>
            <ActionList actions={actions} nameOf={nameOf} />
          </Node>
        </div>
        <div className="grid content-start gap-2 rounded-lg border border-border p-3">
          <span className="flex items-center gap-1 text-xs font-semibold text-muted-foreground">
            <X size={14} aria-hidden /> No match
          </span>
          <Node part="else" kind="Otherwise" title={elseActions.length ? "Run in order" : "Do nothing"} onSelect={onSelect} muted={!elseActions.length}>
            {elseActions.length ? <ActionList actions={elseActions} nameOf={nameOf} /> : conditions.length ? "The message is left alone." : "Not used: every message matches."}
          </Node>
        </div>
      </div>
    </figure>
  );
}

function ActionList({ actions, nameOf }: { actions: Action[]; nameOf: NameOf }) {
  return (
    <ol className="mt-2 grid gap-1 text-sm text-muted-foreground">
      {actions.map((action) => (
        <li key={action.key}>{describeAction(action, nameOf)}</li>
      ))}
    </ol>
  );
}

interface NodeProps {
  part: RulePart;
  kind: string;
  title: string;
  children: ReactNode;
  muted?: boolean;
  onSelect: ((part: RulePart) => void) | undefined;
}

function Node({ part, kind, title, children, muted = false, onSelect }: NodeProps) {
  const className = `grid gap-1 rounded-lg border border-border bg-card p-3 text-left ${muted ? "text-muted-foreground" : ""} ${onSelect ? "cursor-pointer hover:border-primary focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" : ""}`;
  const content = (
    <>
      <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{kind}</span>
      <span className="font-medium">{title}</span>
      <span className="text-sm text-muted-foreground">{children}</span>
    </>
  );
  if (!onSelect) return <div className={className}>{content}</div>;
  return (
    <button type="button" className={className} onClick={() => { onSelect(part); }}>
      {content}
      <span className="visually-hidden">Go to the {kind.toLowerCase()} settings</span>
    </button>
  );
}
