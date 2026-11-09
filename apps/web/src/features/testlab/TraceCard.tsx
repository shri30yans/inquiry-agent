import { Badge } from "@/shared/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import type { TestResult } from "./api";
import { formatElapsed, toolLabel, toolRuns } from "./presentation";

const stateBadge = { confirmed: "success", executed: "secondary", requested: "secondary", failed: "destructive", unknown: "warning" } as const;

/** What the agent did to get there: the tools it used and the note it left. */
export function TraceCard({ result }: { result: TestResult }) {
  const runs = toolRuns(result.tool_evidence);
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">How it got there</CardTitle><CardDescription>Tools run in simulation here: nothing is searched for real customers, saved or sent. Took {formatElapsed(result.elapsed_ms)}.</CardDescription></CardHeader>
      <CardContent className="grid gap-4">
        {runs.length === 0 ? <p className="text-sm text-muted-foreground">The agent answered without using any tools.</p> : (
          <ol className="grid gap-2">
            {runs.map((run) => (
              <li key={run.callId} className="flex items-center justify-between gap-3 text-sm">
                <span>{toolLabel(run.name)}</span>
                <Badge variant={stateBadge[run.state]}>{run.state}</Badge>
              </li>
            ))}
          </ol>
        )}
        {result.rationale ? <blockquote className="border-l-2 border-ai pl-3 text-sm text-muted-foreground"><span className="mb-0.5 block text-xs font-medium uppercase tracking-wide">Agent's note</span>{result.rationale}</blockquote> : null}
        {result.unanswered_questions.length > 0 ? (
          <div className="grid gap-1 text-sm"><p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Could not answer</p><ul className="list-disc pl-5">{result.unanswered_questions.map((question) => <li key={question}>{question}</li>)}</ul></div>
        ) : null}
      </CardContent>
    </Card>
  );
}
