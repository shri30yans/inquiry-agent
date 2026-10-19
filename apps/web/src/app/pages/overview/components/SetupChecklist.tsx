import { Link } from "react-router";
import { CheckCircle2, Circle } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { ErrorState } from "@/shared/ui/error-state";
import type { SetupStep } from "./home";
import { useSetupSteps } from "./useSetupSteps";

/** Setup steps remain visible in their original order, with completion marks. */
export function SetupChecklist() {
  const setup = useSetupSteps();
  const { role } = useWorkspace();

  if (setup.status === "pending") return null;
  if (setup.status === "error") {
    return (
      <Card><CardHeader><CardTitle>Finish setting up</CardTitle></CardHeader><CardContent>
        <ErrorState error={setup.error} onRetry={setup.retry} />
      </CardContent></Card>
    );
  }
  const requiredSteps = setup.steps.filter((step) => !step.optional);
  const optionalSteps = setup.steps.filter((step) => step.optional);
  const done = requiredSteps.filter((step) => step.done).length;
  const coreSetupComplete = requiredSteps.every((step) => step.done);
  if (coreSetupComplete && optionalSteps.every((step) => step.done)) return null;

  return (
    <Card>
      <CardHeader><CardTitle>{coreSetupComplete ? "Core setup complete" : "Finish setting up"}</CardTitle><CardDescription>{coreSetupComplete ? "Your channel can receive messages and use a response policy." : `${done} of ${requiredSteps.length} core steps done.${canManage(role) ? "" : " An owner or admin completes most of these steps."}`}</CardDescription></CardHeader>
      <CardContent className="p-0">
        {!coreSetupComplete && <ol className="divide-y divide-border">{requiredSteps.map((step) => <SetupStepRow key={step.id} step={step} />)}</ol>}
        {optionalSteps.some((step) => !step.done) && <details className="border-t border-border">
          <summary className="cursor-pointer px-5 py-4 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-sm:px-4">Optional setup · {optionalSteps.filter((step) => !step.done).length} remaining</summary>
          <ol className="mt-2 divide-y divide-border">{optionalSteps.map((step) => <SetupStepRow key={step.id} step={step} />)}</ol>
        </details>}
      </CardContent>
    </Card>
  );
}

function SetupStepRow({ step }: { step: SetupStep }) {
  const path = useAccountPath();
  return (
    <li className="flex items-start gap-3 px-5 py-4 max-sm:px-4">
      {step.done ? <CheckCircle2 size={20} className="mt-0.5 shrink-0 text-primary" role="img" aria-label="Done:" /> : <Circle size={20} className="mt-0.5 shrink-0 text-muted-foreground" role="img" aria-label="To do:" />}
      <div className="grid gap-1">
        <Link to={path(...step.to)} className="font-medium underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          {step.label}
        </Link>
        <span className="text-sm text-muted-foreground">{step.detail}</span>
      </div>
    </li>
  );
}
