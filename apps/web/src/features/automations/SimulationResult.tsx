import { Badge } from "@/shared/ui/badge";
import type { Evaluation } from "./api";
import type { MessageChannel } from "./definition";
import { describeAction, summarizeEvaluation, type NameOf } from "./describe";
import { ConditionResults } from "./ConditionResults";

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
    <div className="grid gap-4 rounded-lg border border-border bg-muted/30 p-4">
      <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
        <Badge variant={summary.tone}>Result</Badge> {summary.title}
      </p>
      {stale ? <p role="status" className="text-sm text-muted-foreground">The rule has changed since this test. Run it again to see the current result.</p> : null}
      {evaluation.conditions.length ? <ConditionResults conditions={evaluation.conditions} /> : null}
      {actions.length ? (
        <div>
          <h4 className="font-medium">{evaluation.branch === "else" ? "Otherwise actions" : "Actions"}, in order</h4>
          <ol className="mt-2 grid list-decimal gap-2 pl-5 text-sm">
            {actions.map((action) => (
              <li key={action.key}>{describeAction(action, nameOf)}</li>
            ))}
          </ol>
        </div>
      ) : null}
    </div>
  );
}
