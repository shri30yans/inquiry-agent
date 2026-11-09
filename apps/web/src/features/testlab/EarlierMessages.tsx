import { Plus, X } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";
import type { TestTurn } from "./api";

const MAX_TURNS = 10;

/** The conversation so far, so a follow-up can be tested with its context. */
export function EarlierMessages({ turns, onChange, disabled }: { turns: TestTurn[]; onChange: (turns: TestTurn[]) => void; disabled: boolean }) {
  const update = (index: number, content: string) => { onChange(turns.map((turn, i) => (i === index ? { ...turn, content } : turn))); };
  const remove = (index: number) => { onChange(turns.filter((_, i) => i !== index)); };
  const add = (role: TestTurn["role"]) => { onChange([...turns, { role, content: "" }]); };
  return (
    <fieldset className="grid gap-3" disabled={disabled}>
      <legend className="text-sm font-medium">Earlier messages <span className="font-normal text-muted-foreground">(optional)</span></legend>
      {turns.length === 0 ? <p className="text-xs text-muted-foreground">No earlier messages. The agent sees only the message below.</p> : null}
      <ol className="grid gap-2">
        {turns.map((turn, index) => (
          <li key={index} className="grid gap-1">
            <div className="flex items-center justify-between">
              <label htmlFor={`earlier-${index}`} className="text-xs font-medium text-muted-foreground">{turn.role === "user" ? "Customer" : "Reply sent"} · message {index + 1}</label>
              <Button type="button" variant="ghost" size="icon" className="size-7" aria-label={`Remove earlier message ${index + 1}`} onClick={() => { remove(index); }}><X size={14} aria-hidden /></Button>
            </div>
            <Textarea id={`earlier-${index}`} rows={2} maxLength={4000} value={turn.content} onChange={(event) => { update(index, event.target.value); }} />
          </li>
        ))}
      </ol>
      {turns.length < MAX_TURNS ? (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => { add("user"); }}><Plus size={14} aria-hidden />Customer message</Button>
          <Button type="button" variant="outline" size="sm" onClick={() => { add("assistant"); }}><Plus size={14} aria-hidden />Reply sent</Button>
        </div>
      ) : null}
    </fieldset>
  );
}
