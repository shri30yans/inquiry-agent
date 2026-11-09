import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Label } from "@/shared/ui/label";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import type { KnownAnswer } from "./api";

export function KnownAnswersEditor({
  value,
  onChange,
}: {
  value: KnownAnswer[];
  onChange: (answers: KnownAnswer[]) => void;
}) {
  function update(index: number, patch: Partial<KnownAnswer>) {
    onChange(
      value.map((answer, i) =>
        i === index ? { ...answer, ...patch } : answer,
      ),
    );
  }
  return (
    <section className="grid gap-4" aria-label="Known answers">
      <div>
        <h3 className="font-semibold">
          If the customer says this, reply with this
        </h3>
        <p className="mt-2 text-sm text-muted-foreground">
          These fixed answers run before AI. Phrases must match the entire
          message; capitalization and extra whitespace are ignored. Add
          alternate phrases on separate lines.
        </p>
      </div>
      {value.map((answer, index) => (
        <div
          key={index}
          className="grid gap-4 rounded-lg border border-border p-4"
        >
          <div className="flex items-center justify-between">
            <h4 className="text-sm font-medium">Known answer {index + 1}</h4>
            <Button
              size="sm"
              variant="ghost"
              aria-label={`Remove known answer ${index + 1}`}
              type="button"
              onClick={() => {
                onChange(value.filter((_, i) => i !== index));
              }}
            >
              <Trash2 size={15} aria-hidden />
              Remove
            </Button>
          </div>
          <div className="grid gap-2"><Label htmlFor={`answer-name-${index}`}>{`Answer ${index + 1} name`}</Label><Input
            id={`answer-name-${index}`}
            value={answer.name}
            maxLength={120}
            required
            onChange={(event) => {
              update(index, { name: event.target.value });
            }}
            placeholder="Opening hours"
          /></div>
          <div className="grid gap-2"><Label htmlFor={`answer-phrases-${index}`}>{`Customer phrases for answer ${index + 1}`}</Label><Textarea
            id={`answer-phrases-${index}`}
            value={answer.phrases.join("\n")}
            required
            rows={3}
            onChange={(event) => {
              update(index, { phrases: event.target.value.split("\n") });
            }}
            placeholder={"What are your opening hours?\nWhen are you open?"}
          /></div>
          <div className="grid gap-2"><Label htmlFor={`answer-reply-${index}`}>{`Fixed reply for answer ${index + 1}`}</Label><Textarea
            id={`answer-reply-${index}`}
            value={answer.reply}
            required
            maxLength={800}
            rows={3}
            onChange={(event) => {
              update(index, { reply: event.target.value });
            }}
            placeholder="We’re open Monday to Friday, 9 am to 6 pm."
          /></div>
        </div>
      ))}
      <div>
        <Button type="button"
          variant="secondary"
          disabled={value.length >= 30}
          onClick={() => {
            onChange([...value, { name: "", phrases: [""], reply: "" }]);
          }}
        >
          <Plus size={15} aria-hidden />
          Add known answer
        </Button>
      </div>
    </section>
  );
}
