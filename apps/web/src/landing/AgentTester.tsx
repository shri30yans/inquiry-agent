import { useState, type SyntheticEvent } from "react";
import { ArrowRight } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { ResolutionCard } from "./ResolutionCard";
import { resolveMessage } from "./handling";

const suggestions = [
  "What time do you open on Saturdays?",
  "Can I get a refund for last month's package?",
  "Do you offer massage for horses?",
];

/** Open on a result so the first look shows a draft with sources, not an empty form. */
const INITIAL_QUESTION = suggestions[1] ?? "";

export function AgentTester() {
  const [draft, setDraft] = useState(INITIAL_QUESTION);
  const [asked, setAsked] = useState<string | null>(INITIAL_QUESTION);

  const ask = (question: string) => {
    const trimmed = question.trim();
    if (!trimmed) return;
    setDraft(trimmed);
    setAsked(trimmed);
  };
  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    ask(draft);
  };

  return (
    <section id="agent-test" className="scroll-mt-24 border-y border-border bg-background">
      <div className="mx-auto grid w-full max-w-7xl gap-10 px-4 py-16 sm:px-6 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:gap-12 lg:py-24">
        <div>
          <h2 className="font-heading text-balance text-4xl font-semibold leading-[1.05] tracking-[-0.03em] text-foreground sm:text-5xl">Test the Agent before it talks to customers.</h2>
          <p className="mt-5 max-w-[44ch] text-lg leading-relaxed text-muted-foreground">Ask a real question and see exactly what would happen: the answer, the sources behind it, or the reason it hands off. Nothing is sent until you turn the Agent on.</p>
          <p className="mt-4 max-w-[44ch] text-sm text-muted-foreground">This preview uses a small knowledge base for a fictional studio. In Inquiry you test against your own.</p>
        </div>
        <div className="rounded-2xl border border-border bg-card p-4 shadow-card sm:p-6">
          <form onSubmit={onSubmit} className="flex gap-2" aria-label="Ask the Agent">
            <Input value={draft} onChange={(event) => { setDraft(event.target.value); }} placeholder="Ask a customer question" aria-label="Customer question" className="h-11" />
            <Button type="submit" className="h-11 bg-ai px-4 text-ai-foreground hover:bg-ai/90" disabled={!draft.trim()}>Ask <ArrowRight size={15} aria-hidden /></Button>
          </form>
          <ul aria-label="Example questions" className="mt-3 flex flex-wrap gap-2">
            {suggestions.map((suggestion) => (
              <li key={suggestion}><button type="button" onClick={() => { ask(suggestion); }} className="rounded-full border border-border bg-background px-3 py-1.5 text-left text-sm text-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">{suggestion}</button></li>
            ))}
          </ul>
          <div className="mt-5" aria-live="polite">
            {asked ? <ResolutionCard key={asked} resolution={resolveMessage(asked)} /> : <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">Choose an example or type your own question.</p>}
          </div>
        </div>
      </div>
    </section>
  );
}
