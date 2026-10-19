import { useState } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { useKnowledge, useUnansweredActions, useUnansweredQuestions } from "./api";
import { KnowledgeFormDialog, type FormTarget } from "./KnowledgeFormDialog";
import { KnowledgeLibrary } from "./KnowledgeLibrary";

/** The approved facts the reply assistant may cite, with their review and version workflow. */
export function KnowledgePage() {
  const knowledge = useKnowledge();
  const unanswered = useUnansweredQuestions();
  const unansweredActions = useUnansweredActions();
  const [target, setTarget] = useState<FormTarget | null>(null);
  const canManage = knowledge.data?.can_manage ?? false;

  return (
    <div className="grid gap-6 p-4 sm:p-6">
      <PageHeader title="Knowledge" description="Approved information the AI can use when drafting. Start with a title and a verified fact, then publish it. Fixed replies triggered by exact phrases belong in response policies." actions={canManage ? <Button onClick={() => { setTarget({ mode: "create" }); }}><Plus size={16} aria-hidden />Add knowledge</Button> : null} />
      {knowledge.isPending ? <LoadingState label="Loading knowledge" /> : null}
      {knowledge.isError ? <ErrorState error={knowledge.error} onRetry={() => { void knowledge.refetch(); }} /> : null}
      {knowledge.data ? <KnowledgeLibrary list={knowledge.data} onOpenForm={setTarget} /> : null}
      <section aria-labelledby="unanswered-heading" className="mt-6 rounded-xl border border-border bg-card p-5">
        <h2 id="unanswered-heading" className="text-lg font-semibold">Questions that need an answer</h2>
        <p className="mt-1 text-sm text-muted-foreground">Questions the assistant could not answer are collected here. Add a verified answer once and it becomes a draft in this library.</p>
        {unanswered.isPending ? <p className="mt-4 text-sm text-muted-foreground" role="status">Loading unanswered questions…</p> : null}
        {unanswered.isError ? <ErrorState error={unanswered.error} onRetry={() => { void unanswered.refetch(); }} /> : null}
        {unanswered.data?.items.length === 0 ? <p className="mt-4 text-sm text-muted-foreground">No unanswered questions yet. Questions that need follow-up will appear here.</p> : null}
        {unansweredActions.resolve.isSuccess ? <p role="status" className="mt-3 text-sm text-muted-foreground">Answer added as a draft in the knowledge library.</p> : null}
        {unansweredActions.dismiss.isError ? <p role="alert" className="mt-3 text-sm text-destructive">Could not dismiss this question. Please try again.</p> : null}
        <ul className="mt-4 divide-y divide-border">
          {unanswered.data?.items.map((question) => <li key={question.id} className="grid gap-3 py-4 sm:grid-cols-[1fr_auto]">
            <div><p className="font-medium">{question.text}</p><p className="mt-1 text-xs text-muted-foreground">Asked {question.repeats} {question.repeats === 1 ? "time" : "times"}</p>
              {knowledge.data?.can_manage ? <details className="mt-3"><summary className="w-fit cursor-pointer rounded-md border border-border px-3 py-2 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">Add an answer</summary>
                <form className="mt-3 grid gap-2" onSubmit={(event) => { event.preventDefault(); const form = event.currentTarget; const field = new FormData(form).get("answer"); if (typeof field !== "string" || !field.trim()) return; unansweredActions.resolve.mutate({ questionId: question.id, answer: field.trim() }); }}>
                  <Label htmlFor={`answer-${question.id}`}>Verified answer</Label><Textarea id={`answer-${question.id}`} name="answer" required rows={3} />
                  {unansweredActions.resolve.isError ? <p role="alert" className="text-sm text-destructive">Could not save this answer. Please try again.</p> : null}
                  <Button type="submit" disabled={unansweredActions.resolve.isPending} className="w-fit">{unansweredActions.resolve.isPending ? "Saving…" : "Save as draft"}</Button>
                </form>
              </details> : null}
            </div>
            {knowledge.data?.can_manage ? <Button type="button" variant="outline" className="h-fit" onClick={() => { unansweredActions.dismiss.mutate(question.id); }} disabled={unansweredActions.dismiss.isPending}>Dismiss</Button> : null}
          </li>)}
        </ul>
      </section>
      <KnowledgeFormDialog target={target} onClose={() => { setTarget(null); }} />
    </div>
  );
}
