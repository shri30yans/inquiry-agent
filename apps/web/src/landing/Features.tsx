import type { ReactNode } from "react";
import { BookOpen, Check, History, ShieldCheck, UserRound } from "lucide-react";
import { Badge } from "@/shared/ui/badge";
import { cn } from "@/shared/lib/cn";

function Tile({ title, body, className, children }: { title: string; body: string; className?: string; children: ReactNode }) {
  return (
    <article className={cn("flex flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-card transition-shadow duration-base hover:shadow-pop", className)}>
      <div aria-hidden className="border-b border-border bg-background p-5">{children}</div>
      <div className="p-5 sm:p-6">
        <h3 className="font-heading text-xl font-normal leading-tight tracking-[-0.02em] text-foreground">{title}</h3>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{body}</p>
      </div>
    </article>
  );
}

function CitedReply() {
  return (
    <div className="grid max-w-md gap-2">
      <p className="w-fit rounded-xl rounded-bl-sm bg-secondary px-3.5 py-2.5 text-sm text-foreground">Yes. Appointments can be changed free of charge up to 24 hours before.</p>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="outline" className="gap-1.5 bg-card font-medium"><BookOpen size={12} />Booking policy, v3</Badge>
        <Badge variant="success" className="gap-1.5"><ShieldCheck size={12} />Checked before sending</Badge>
      </div>
    </div>
  );
}

function TestResult() {
  return (
    <div className="grid gap-2 rounded-xl border border-border bg-card p-3 text-sm">
      <div className="flex items-center justify-between"><span className="text-muted-foreground">Decision</span><Badge variant="ai">Draft for approval</Badge></div>
      <div className="flex items-center justify-between"><span className="text-muted-foreground">Sources</span><span className="text-foreground">Refund policy</span></div>
      <div className="flex items-center justify-between"><span className="text-muted-foreground">Sent to customer</span><span className="font-medium text-foreground">Nothing</span></div>
    </div>
  );
}

function VersionList() {
  const versions = [{ name: "Version 3", note: "Live", live: true }, { name: "Version 2", note: "Roll back", live: false }, { name: "Version 1", note: "Roll back", live: false }];
  return (
    <ul className="grid gap-1.5 text-sm">
      {versions.map((version) => (
        <li key={version.name} className={cn("flex items-center justify-between rounded-lg border px-3 py-1.5", version.live ? "border-ai/40 bg-ai-muted text-ai-muted-foreground" : "border-border bg-card text-muted-foreground")}>
          <span className="inline-flex items-center gap-2 font-medium"><History size={13} />{version.name}</span><span className="text-xs">{version.note}</span>
        </li>
      ))}
    </ul>
  );
}

function Qualification() {
  return (
    <div className="grid gap-2 text-sm">
      <div className="flex flex-wrap gap-1.5">{["Name", "Email", "Budget"].map((field) => <Badge key={field} variant="outline" className="bg-card font-medium">{field}</Badge>)}</div>
      <p className="inline-flex items-center gap-2 text-foreground"><Check size={14} className="text-success" />Saved to the contact, lead created</p>
    </div>
  );
}

function Takeover() {
  return (
    <div className="grid gap-2 text-sm">
      <p className="inline-flex items-center gap-2 text-foreground"><span className="grid size-7 place-items-center rounded-full bg-warning-muted text-warning-muted-foreground"><UserRound size={14} /></span>Sam took over this conversation</p>
      <p className="rounded-lg bg-note-muted px-3 py-2 text-note-muted-foreground">Team note: customer is a returning client.</p>
    </div>
  );
}

export function Features() {
  return (
    <section id="features" className="mx-auto w-full max-w-7xl scroll-mt-24 px-4 pb-16 sm:px-6 lg:pb-24">
      <h2 className="max-w-[24ch] text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] text-foreground sm:text-5xl">Built so the Agent never gets ahead of your team.</h2>
      <div className="mt-12 grid gap-4 lg:grid-cols-6">
        <Tile className="lg:col-span-4" title="Answers only from what you have approved" body="The Agent replies from published knowledge and cites it. The reply is checked against current knowledge again before it is sent, and anything uncertain is held for review.">
          <CitedReply />
        </Tile>
        <Tile className="lg:col-span-2" title="Test before it talks to customers" body="Run a message through the Agent and see the decision, the reply and the sources. Nothing is created or sent.">
          <TestResult />
        </Tile>
        <Tile className="lg:col-span-2" title="Publish, then roll back" body="Each publish is a snapshot of the guidance, safety rules and knowledge. Return to an earlier one in a single step.">
          <VersionList />
        </Tile>
        <Tile className="lg:col-span-2" title="Collects what is missing" body="Define the details you need. The Agent asks for them, stores them on the contact and creates the lead.">
          <Qualification />
        </Tile>
        <Tile className="lg:col-span-2" title="One inbox, one owner" body="Assign, add private notes and take over any conversation. When a person takes over, the Agent stops.">
          <Takeover />
        </Tile>
      </div>
    </section>
  );
}
