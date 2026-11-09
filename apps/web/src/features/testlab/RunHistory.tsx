import { cn } from "@/shared/lib/cn";
import type { Decision, TestResult, TestScenario } from "./api";

export interface Run {
  id: number;
  agentName: string;
  scenario: TestScenario;
  result: TestResult;
}

const dot: Record<Decision, string> = { send: "bg-success", handoff: "bg-info", draft: "bg-info", hold: "bg-warning" };
const word: Record<Decision, string> = { send: "Sent", handoff: "Handoff", draft: "Draft", hold: "Held" };

/** This session's runs, newest first, so one change can be compared against the last result. */
export function RunHistory({ runs, selectedId, onSelect }: { runs: Run[]; selectedId: number | undefined; onSelect: (id: number) => void }) {
  if (runs.length === 0) return null;
  return (
    <nav aria-label="Runs in this session" className="grid gap-2">
      <h2 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">This session</h2>
      <ol className="grid gap-1">
        {runs.map((run) => (
          <li key={run.id}>
            <button type="button" aria-current={run.id === selectedId ? "true" : undefined} onClick={() => { onSelect(run.id); }}
              className={cn("flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring", run.id === selectedId ? "bg-accent" : "hover:bg-accent/60")}>
              <span className={cn("size-2 shrink-0 rounded-full", dot[run.result.decision])} aria-hidden />
              <span className="sr-only">{word[run.result.decision]}: </span>
              <span className="min-w-0 flex-1 truncate">{run.scenario.message}</span>
              <span className="shrink-0 text-xs text-muted-foreground">{run.result.version === "live" ? "Live" : "Draft"}</span>
            </button>
          </li>
        ))}
      </ol>
    </nav>
  );
}
