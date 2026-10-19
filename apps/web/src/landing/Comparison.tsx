import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";

const rows = [
  { situation: "A customer asks something you have already answered", inquiry: "Your approved answer is sent word for word. No AI is involved.", typical: "The model writes a new answer each time." },
  { situation: "Nothing approved covers the question", inquiry: "A teammate gets the question with the whole conversation. The Agent does not guess.", typical: "A best guess, or a generic fallback message." },
  { situation: "You change the Agent's instructions", inquiry: "Test it first, publish a version, and roll back if it is worse.", typical: "Changes apply to live customers straight away." },
  { situation: "An action cannot be confirmed", inquiry: "The conversation goes to a person. The Agent may not claim it worked.", typical: "The Agent reports success it cannot verify." },
];

export function Comparison() {
  return (
    <section className="border-y border-border bg-background">
      <div className="mx-auto w-full max-w-7xl px-4 py-16 sm:px-6 lg:py-24">
        <h2 className="max-w-[22ch] text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] text-foreground sm:text-5xl">What happens when the answer is not obvious.</h2>
        <div className="mt-10 overflow-x-auto rounded-2xl border border-border bg-card shadow-card">
          <Table className="min-w-[44rem]">
            <TableHeader>
              <TableRow>
                <TableHead className="w-[28%] px-5 py-3">Situation</TableHead>
                <TableHead className="w-[40%] py-3 text-ai-muted-foreground">With Inquiry</TableHead>
                <TableHead className="py-3">Typical AI chatbot</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((row) => (
                <TableRow key={row.situation}>
                  <TableCell className="px-5 py-4 align-top text-sm font-medium text-foreground">{row.situation}</TableCell>
                  <TableCell className="py-4 align-top text-sm text-foreground">{row.inquiry}</TableCell>
                  <TableCell className="py-4 align-top text-sm text-muted-foreground">{row.typical}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <p className="mt-3 text-sm text-muted-foreground">The right column describes common patterns, not any one product.</p>
      </div>
    </section>
  );
}
