import { Badge } from "@/shared/ui/Badge";
import type { Evaluation } from "./api";
import type { MessageChannel } from "./definition";
import { describeAction, summarizeEvaluation, type NameOf } from "./describe";
import { ConditionResults } from "./ConditionResults";
import styles from "./SimulationResult.module.css";

interface SimulationResultProps {
  evaluation: Evaluation;
  channel: MessageChannel;
  channelMatched: boolean;
  stale: boolean;
  nameOf: NameOf;
}

/** The server's evaluation of a sample message, in words. */
export function SimulationResult({ evaluation, channel, channelMatched, stale, nameOf }: SimulationResultProps) {
  const summary = summarizeEvaluation(evaluation, channel, channelMatched);
  const actions = evaluation.actions ?? [];
  return (
    <div className={styles.result}>
      <p className={styles.headline}>
        <Badge tone={summary.tone}>Result</Badge> {summary.title}
      </p>
      {stale ? <p className={styles.stale}>The rule has changed since this test. Run it again to see the current result.</p> : null}
      {evaluation.conditions.length ? <ConditionResults conditions={evaluation.conditions} /> : null}
      {actions.length ? (
        <div>
          <h4 className={styles.subheading}>{evaluation.branch === "else" ? "Otherwise actions" : "Actions"}, in order</h4>
          <ol className={styles.actions}>
            {actions.map((action) => (
              <li key={action.key}>{describeAction(action, nameOf)}</li>
            ))}
          </ol>
        </div>
      ) : null}
    </div>
  );
}
