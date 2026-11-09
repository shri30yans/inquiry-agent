import { Badge } from "@/shared/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import type { TestResult, TestSegment, TestSource } from "./api";
import { citationNumbers, orderSources, splitAroundQuote } from "./presentation";

/** The approved knowledge the agent saw, with the exact sentence each fact quotes highlighted. */
export function SourcesCard({ result }: { result: TestResult }) {
  const numbers = citationNumbers(result.segments);
  const sources = orderSources(result.sources, numbers);
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">Sources</CardTitle><CardDescription>Approved knowledge retrieved for this message. Numbers match the reply.</CardDescription></CardHeader>
      <CardContent className="grid gap-3">
        {sources.length === 0 ? <p className="text-sm text-muted-foreground">No approved knowledge matched this message, so the agent had nothing it could cite.</p> : null}
        {sources.map((source) => <Source key={source.id} source={source} number={numbers.get(source.id)} quotes={quotesFor(result.segments, source.id)} />)}
      </CardContent>
    </Card>
  );
}

function quotesFor(segments: TestSegment[], entryId: string): string[] {
  return segments.filter((segment) => segment.kind === "fact" && segment.entry_id === entryId).map((segment) => segment.quote);
}

function Source({ source, number, quotes }: { source: TestSource; number: number | undefined; quotes: string[] }) {
  return (
    <article id={`source-${source.id}`} className="grid gap-2 rounded-md border border-border p-3">
      <header className="flex flex-wrap items-center gap-2">
        {number ? <span className="grid size-5 place-items-center rounded-full bg-ai-muted font-mono text-[11px] text-ai-muted-foreground" aria-label={`Source ${number}`}>{number}</span> : null}
        <h4 className="text-sm font-medium">{source.title}</h4>
        <span className="text-xs text-muted-foreground">v{source.version}</span>
        <Badge variant={source.cited ? "ai" : "secondary"} className="ml-auto">{source.cited ? "Used" : "Retrieved, not used"}</Badge>
      </header>
      <p className="text-sm text-muted-foreground"><Highlighted body={source.body} quotes={quotes} /></p>
    </article>
  );
}

/** Marks every quoted sentence. Quotes that do not appear in the entry are not marked, which the checks report separately. */
function Highlighted({ body, quotes }: { body: string; quotes: string[] }) {
  const first = quotes.map((quote) => splitAroundQuote(body, quote)).find((parts) => parts !== null);
  if (!first) return <>{body}</>;
  return <>{first.before}<mark className="rounded-sm bg-ai-muted px-0.5 text-foreground">{first.quoted}</mark>{first.after}</>;
}
