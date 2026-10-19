import { AlertTriangle } from "lucide-react";

/** Parts of a described goal that message rules cannot do, reported with a generated draft. */
export function LimitationsNotice({ items }: { items: string[] }) {
  return (
    <aside className="grid gap-2 rounded-lg border border-border bg-muted/50 p-4" aria-label="What this draft cannot do">
      <p className="flex items-center gap-2 font-medium">
        <AlertTriangle size={16} aria-hidden /> Part of your request can’t be automated
      </p>
      <ul className="grid list-disc gap-1 pl-5 text-sm text-muted-foreground">
        {items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    </aside>
  );
}
