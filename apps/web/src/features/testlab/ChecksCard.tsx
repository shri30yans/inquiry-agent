import { Check, Minus, X } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import type { TestCheck } from "./api";
import { checkStateLabel } from "./presentation";

function Mark({ state }: { state: TestCheck["state"] }) {
  const common = "grid size-5 shrink-0 place-items-center rounded-full";
  if (state === "pass") return <span className={cn(common, "bg-success-muted text-success-muted-foreground")}><Check size={12} aria-hidden /></span>;
  if (state === "fail") return <span className={cn(common, "bg-destructive/10 text-destructive")}><X size={12} aria-hidden /></span>;
  return <span className={cn(common, "border border-border text-muted-foreground")}><Minus size={12} aria-hidden /></span>;
}

/** Every check the reply faced, passed or not, so a builder sees what was verified and not only what went wrong. */
export function ChecksCard({ checks }: { checks: TestCheck[] }) {
  if (checks.length === 0) return null;
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">Safety checks</CardTitle><CardDescription>A reply is only sent automatically when every check passes.</CardDescription></CardHeader>
      <CardContent>
        <ul className="grid gap-3">
          {checks.map((check) => (
            <li key={check.id} className="flex items-start gap-3">
              <Mark state={check.state} />
              <div className="grid gap-0.5">
                <p className="text-sm font-medium">{check.label}<span className="sr-only">: {checkStateLabel[check.state]}</span></p>
                {check.detail ? <p className={cn("text-xs", check.state === "fail" ? "text-destructive" : "text-muted-foreground")}>{check.detail}</p> : null}
              </div>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
