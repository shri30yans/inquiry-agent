import type { ReactNode } from "react";
import { Check, X } from "lucide-react";
import type { Action, DraftDefinition } from "./definition";
import { channelList, describeAction, describeCondition, matchModeLabels, type NameOf } from "./describe";
import styles from "./FlowMap.module.css";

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
    <figure className={styles.map} aria-label="Rule map">
      <Node part="trigger" kind="Trigger" title="New incoming message" onSelect={onSelect}>
        {channelList(definition.trigger.channels)}
      </Node>
      <span className={styles.connector} aria-hidden />
      <Node part="conditions" kind="Check" title={conditions.length ? `Matches ${matchModeLabels[definition.match_mode]}` : "Every message matches"} onSelect={onSelect}>
        {conditions.length ? (
          <ul className={styles.items}>
            {conditions.map((condition) => (
              <li key={condition.key}>{condition.value.trim() ? describeCondition(condition) : "Condition without text"}</li>
            ))}
          </ul>
        ) : (
          "No conditions"
        )}
      </Node>
      <div className={styles.fork}>
        <div className={styles.lane}>
          <span className={[styles.outcome, styles.match].join(" ")}>
            <Check size={14} aria-hidden /> Match
          </span>
          <Node part="then" kind="Then" title="Run in order" onSelect={onSelect}>
            <ActionList actions={actions} nameOf={nameOf} />
          </Node>
        </div>
        <div className={styles.lane}>
          <span className={[styles.outcome, styles.noMatch].join(" ")}>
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
    <ol className={styles.items}>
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
  const className = [styles.node, styles[part], muted ? styles.muted : ""].filter(Boolean).join(" ");
  const content = (
    <>
      <span className={styles.kind}>{kind}</span>
      <span className={styles.title}>{title}</span>
      <span className={styles.detail}>{children}</span>
    </>
  );
  if (!onSelect) return <div className={className}>{content}</div>;
  return (
    <button type="button" className={[className, styles.interactive].join(" ")} onClick={() => { onSelect(part); }}>
      {content}
      <span className="visually-hidden">Go to the {kind.toLowerCase()} settings</span>
    </button>
  );
}
