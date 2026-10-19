import { useState } from "react";
import { BookOpen, Check, UserRound } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { cn } from "@/shared/lib/cn";
import { bays } from "./bays";
import type { Resolution } from "./handling";

function SourceList({ sources }: { sources: string[] }) {
  if (sources.length === 0) return null;
  return (
    <ul aria-label="Sources" className="mt-3 flex flex-wrap gap-2">
      {sources.map((source) => (
        <li key={source} className="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-2.5 py-1 text-xs font-medium text-foreground">
          <BookOpen size={12} aria-hidden /> {source}
        </li>
      ))}
    </ul>
  );
}

function ApprovalActions() {
  const [sent, setSent] = useState(false);
  if (sent) {
    return <p role="status" className="mt-4 inline-flex items-center gap-2 text-sm font-medium text-success"><Check size={15} aria-hidden /> Approved and sent by a teammate</p>;
  }
  return (
    <div className="mt-4 flex flex-wrap gap-2">
      <Button size="sm" className="bg-ai text-ai-foreground hover:bg-ai/90" onClick={() => { setSent(true); }}>Approve and send</Button>
      <Button size="sm" variant="outline" disabled>Edit</Button>
    </div>
  );
}

/** What the product decided for one message, and why. Remount per message so local state resets. */
export function ResolutionCard({ resolution }: { resolution: Resolution }) {
  const bay = bays[resolution.path];
  return (
    <div className="animate-rise-in rounded-xl border border-border bg-card p-4 sm:p-5">
      <p className="flex flex-wrap items-center gap-2 text-sm">
        <span className={cn("rounded-md px-2 py-0.5 text-xs font-semibold", bay.plate)}>{bay.label}</span>
        <span className="font-medium text-foreground">{resolution.method}</span>
      </p>
      <p className="mt-3 text-sm text-muted-foreground">{resolution.reason}</p>
      {resolution.reply ? (
        <blockquote className="mt-3 rounded-lg bg-secondary p-3 text-sm leading-relaxed text-foreground">
          <span className="mb-1 block text-xs font-semibold text-muted-foreground">{resolution.path === "approval" ? "Draft reply" : "Reply sent"}</span>
          {resolution.reply}
        </blockquote>
      ) : null}
      {resolution.assignee ? (
        <p className="mt-3 inline-flex items-center gap-2 text-sm font-medium text-foreground"><UserRound size={15} aria-hidden /> Assigned to {resolution.assignee}, with the full conversation</p>
      ) : null}
      <SourceList sources={resolution.sources} />
      {resolution.path === "approval" ? <ApprovalActions /> : null}
    </div>
  );
}
