import { useState } from "react";
import { Check } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";

interface QueueItem {
  id: string;
  customer: string;
  message: string;
  reason: string;
  waiting: string;
}

const queue: QueueItem[] = [
  { id: "q1", customer: "Tom Reilly", message: "I'm unhappy with how my last session went.", reason: "Complaint", waiting: "12 min" },
  { id: "q2", customer: "Lena Fischer", message: "Do you treat sports injuries for under-16s?", reason: "No approved source", waiting: "34 min" },
  { id: "q3", customer: "Priya Nair", message: "Can I get a refund for last month's package?", reason: "Refund needs approval", waiting: "1 h 05 min" },
];

export function HandoffQueue() {
  const [mine, setMine] = useState<ReadonlySet<string>>(new Set());
  const take = (id: string) => { setMine((current) => new Set(current).add(id)); };

  return (
    <section className="border-t border-border bg-background">
      <div className="mx-auto grid w-full max-w-7xl gap-10 px-4 py-16 sm:px-6 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:gap-12 lg:py-24">
        <div>
          <h2 className="font-heading text-balance text-4xl font-semibold leading-[1.05] tracking-[-0.03em] text-foreground sm:text-5xl">When a person is needed, nothing falls through.</h2>
          <p className="mt-5 max-w-[44ch] text-lg leading-relaxed text-muted-foreground">Every handoff lands in one queue with the reason, the customer's words and how long they've waited. Take it, and the rest of the team sees it's covered.</p>
        </div>
        <div className="overflow-hidden rounded-2xl border border-border bg-card shadow-card">
          <div className="flex items-center justify-between border-b border-border px-4 py-3">
            <h3 className="text-sm font-semibold text-foreground">Needs attention</h3>
            <span className="text-xs text-muted-foreground">Illustrative · try "Take"</span>
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="px-4">Customer</TableHead>
                <TableHead>Reason</TableHead>
                <TableHead>Waiting</TableHead>
                <TableHead className="pr-4 text-right"><span className="sr-only">Action</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {queue.map((item) => (
                <TableRow key={item.id}>
                  <TableCell className="px-4 py-3 align-top">
                    <span className="block text-sm font-medium text-foreground">{item.customer}</span>
                    <span className="mt-0.5 block max-w-[30ch] text-sm text-muted-foreground">{item.message}</span>
                  </TableCell>
                  <TableCell className="align-top text-sm text-foreground">{item.reason}</TableCell>
                  <TableCell className="align-top text-sm tabular-nums text-foreground">{item.waiting}</TableCell>
                  <TableCell className="pr-4 text-right align-top">
                    {mine.has(item.id)
                      ? <span className="inline-flex items-center gap-1.5 text-sm font-medium text-success"><Check size={14} aria-hidden /> Yours</span>
                      : <Button size="sm" variant="outline" onClick={() => { take(item.id); }}>Take<span className="sr-only"> {item.customer}'s message</span></Button>}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </div>
    </section>
  );
}
