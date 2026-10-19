import { Check, CircleDashed, Loader2, TriangleAlert } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import { SETUP_STEPS, type StepState } from "./setup";
import type { StepStates } from "./useAutoReplySetup";

const stateLabel: Record<StepState, string> = { pending: "Waiting", running: "In progress", done: "Done", failed: "Needs attention" };

function StepIcon({ state }: { state: StepState }) {
  if (state === "done") return <span className="grid size-6 place-items-center rounded-full bg-success-muted text-success-muted-foreground"><Check size={14} aria-hidden /></span>;
  if (state === "running") return <span className="grid size-6 place-items-center rounded-full bg-ai-muted text-ai-muted-foreground"><Loader2 size={14} className="animate-spin motion-reduce:animate-none" aria-hidden /></span>;
  if (state === "failed") return <span className="grid size-6 place-items-center rounded-full bg-destructive/10 text-destructive"><TriangleAlert size={14} aria-hidden /></span>;
  return <span className="grid size-6 place-items-center rounded-full border border-border text-muted-foreground"><CircleDashed size={14} aria-hidden /></span>;
}

/** The four setup steps with a word and an icon for each state, announced politely as they change. */
export function SetupProgressPanel({ steps }: { steps: StepStates }) {
  return (
    <ol className="grid gap-1" aria-label="Setup progress" aria-live="polite">
      {SETUP_STEPS.map((step) => {
        const state = steps[step.id];
        return (
          <li key={step.id} className={cn("flex items-start gap-3 rounded-md px-2 py-2.5", state === "running" && "bg-accent")}>
            <StepIcon state={state} />
            <div className="grid min-w-0 gap-0.5">
              <p className={cn("text-sm font-medium", state === "pending" && "text-muted-foreground")}>
                {step.title}
                <span className="sr-only">: {stateLabel[state]}</span>
              </p>
              <p className="text-xs text-muted-foreground">{step.detail}</p>
            </div>
          </li>
        );
      })}
    </ol>
  );
}
