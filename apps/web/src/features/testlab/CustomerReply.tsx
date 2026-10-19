import { cn } from "@/shared/lib/cn";
import type { TestResult } from "./api";
import { citationNumbers } from "./presentation";

/**
 * The reply as the customer would read it. Facts are marked and numbered to
 * match the source list, and a segment that failed a check is underlined in
 * the destructive color with its problem available to assistive technology.
 */
export function CustomerReply({ result, title }: { result: TestResult; title: string }) {
  const numbers = citationNumbers(result.segments);
  const composed = result.segments.length > 0;
  return (
    <section aria-labelledby="reply-title" className="grid gap-2">
      <h3 id="reply-title" className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{title}</h3>
      <div className={cn("rounded-lg border p-4 text-sm leading-relaxed", result.decision === "hold" ? "border-dashed border-warning bg-warning-muted/40" : "border-border bg-card")}>
        {composed ? (
          <p className="whitespace-pre-wrap">
            {result.segments.map((segment, index) => {
              const failed = segment.issues.length > 0;
              const cited = segment.kind === "fact" ? numbers.get(segment.entry_id) : undefined;
              return (
                <span key={index}>
                  {index > 0 && !segment.text.startsWith("\n") ? " " : null}
                  <span className={cn(segment.kind === "fact" && "rounded-sm bg-ai-muted px-0.5 text-foreground", failed && "underline decoration-destructive decoration-2 underline-offset-4")}>{segment.text}</span>
                  {cited ? <sup className="ml-0.5 font-mono text-[10px] text-ai-muted-foreground"><span className="sr-only">source </span>{cited}</sup> : null}
                  {failed ? <span className="sr-only"> (failed a check: {segment.issues.join(" ")})</span> : null}
                </span>
              );
            })}
          </p>
        ) : (
          <p className="whitespace-pre-wrap">{result.reply}</p>
        )}
      </div>
      {!composed && result.decision === "handoff" ? <p className="text-xs text-muted-foreground">This is the fixed handoff message from the reply policy. The agent does not write it.</p> : null}
      {composed ? <Legend /> : null}
    </section>
  );
}

function Legend() {
  return (
    <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
      <span><span className="rounded-sm bg-ai-muted px-1 text-foreground">Highlighted</span> text states a fact and cites a source</span>
      <span><span className="underline decoration-destructive decoration-2 underline-offset-4">Underlined</span> text failed a check</span>
    </p>
  );
}
