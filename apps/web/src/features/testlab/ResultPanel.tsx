import { useEffect, useRef } from "react";
import { CircleCheck, Hand, ShieldAlert } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import type { TestResult } from "./api";
import { ChecksCard } from "./ChecksCard";
import { CustomerReply } from "./CustomerReply";
import { decisionView, type Tone } from "./presentation";
import { SourcesCard } from "./SourcesCard";
import { TraceCard } from "./TraceCard";

const toneClass: Record<Tone, string> = {
  success: "border-success/40 bg-success-muted text-success-muted-foreground",
  warning: "border-warning/50 bg-warning-muted text-warning-muted-foreground",
  info: "border-info/40 bg-info-muted text-info-muted-foreground",
};

function ToneIcon({ tone }: { tone: Tone }) {
  if (tone === "success") return <CircleCheck size={20} aria-hidden />;
  if (tone === "warning") return <ShieldAlert size={20} aria-hidden />;
  return <Hand size={20} aria-hidden />;
}

/** One run's full result: the outcome first, then the reply, the evidence and the checks. */
export function ResultPanel({ result, policySendsAutomatically }: { result: TestResult; policySendsAutomatically: boolean }) {
  const view = decisionView(result.decision, policySendsAutomatically);
  const heading = useRef<HTMLHeadingElement>(null);
  // A new result takes focus, which brings the outcome into view and has it read out.
  useEffect(() => { heading.current?.focus(); }, [result]);
  return (
    <div className="grid gap-5" aria-live="polite">
      <div className={cn("flex items-start gap-3 rounded-lg border p-4", toneClass[view.tone])}>
        <ToneIcon tone={view.tone} />
        <div className="grid gap-0.5">
          <h2 ref={heading} tabIndex={-1} className="text-base font-semibold focus:outline-none">{view.label}</h2>
          <p className="text-sm">{result.reason}</p>
        </div>
      </div>
      <CustomerReply result={result} title={view.replyTitle} />
      <div className="grid gap-5 xl:grid-cols-2">
        <SourcesCard result={result} />
        <div className="grid content-start gap-5">
          <ChecksCard checks={result.checks} />
          <TraceCard result={result} />
        </div>
      </div>
    </div>
  );
}
