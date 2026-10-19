import { useState } from "react";
import { useRejectDraft } from "./queries";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Sparkles } from "lucide-react";
import type { AssistantDraft } from "./api";

export function DraftReview({ drafts, onUse }: { drafts: AssistantDraft[]; onUse: (draft: AssistantDraft) => void }) {
  const reject = useRejectDraft();
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [errorDraft, setErrorDraft] = useState("");
  if (drafts.length === 0) return null;

  return <section className="grid gap-3 border-b border-border px-5 pb-4 pt-5" aria-label="AI draft review"><div className="flex items-center gap-2"><Sparkles size={17} className="text-ai" aria-hidden /><h3 className="text-sm font-semibold">AI draft</h3><span className="rounded-full bg-warning-muted px-2.5 py-1 text-[11px] font-medium text-warning-muted-foreground">Needs human review</span></div>{drafts.map((draft) => <article key={draft.id} className="grid gap-3 rounded-2xl border border-border bg-card p-4 shadow-card">
    <div className="flex flex-wrap items-center justify-between gap-2"><div><p className="text-sm font-medium">{draft.category || "Suggested reply"}</p><p className="mt-0.5 text-xs text-muted-foreground">{draft.source === "known_answer" ? "Approved answer" : `AI draft${draft.confidence == null ? "" : ` · ${Math.round(draft.confidence * 100)}% confidence`}`}</p></div><Button size="sm" className="rounded-lg" onClick={() => { onUse(draft); }}>Use draft</Button></div>
    <p className="whitespace-pre-wrap rounded-xl bg-ai-muted/35 px-3.5 py-3 text-sm leading-6">{draft.body_text}</p>
    {draft.rationale && <p className="text-xs text-muted-foreground">{draft.rationale}</p>}
    {draft.knowledge_context?.length ? <details className="text-sm"><summary className="cursor-pointer">Sources ({draft.knowledge_context.length})</summary><ul className="mt-2 list-inside list-disc text-muted-foreground">{draft.knowledge_context.map((source) => <li key={`${source.id}-${source.version}`}>{source.title}{source.source_label ? ` · ${source.source_label}` : ""}</li>)}</ul></details> : null}
    <div className="flex flex-wrap gap-2"><Input className="min-w-40 flex-1" aria-label={`Reason to reject ${draft.category || "draft"}`} maxLength={1000} placeholder="Reason to reject" value={reasons[draft.id] ?? ""} onChange={(event) => { setReasons((old) => ({ ...old, [draft.id]: event.target.value })); }} /><Button variant="outline" size="sm" disabled={!reasons[draft.id]?.trim() || reject.isPending} onClick={() => { reject.mutate({ draftId: draft.id, reason: reasons[draft.id]?.trim() ?? "" }, { onSuccess: () => { setErrorDraft(""); }, onError: () => { setErrorDraft(draft.id); } }); }}>{reject.isPending ? "Rejecting…" : "Reject"}</Button></div>
    {errorDraft === draft.id && <p role="alert" className="text-sm text-destructive">{reject.error instanceof Error ? reject.error.message : "Draft could not be rejected."}</p>}
  </article>)}</section>;
}
