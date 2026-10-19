import { Globe, Mail, MessageCircle, Sparkle, type LucideIcon } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import { bays, bayOrder } from "./bays";
import type { HandlingPath } from "./handling";

interface Stage {
  title: string;
  body: string;
  outcome: HandlingPath;
  outcomes: string;
}

/** The evaluation order is the point: each message stops at the first stage that can safely own it. */
const stages: readonly Stage[] = [
  { title: "A known answer matches", body: "Questions you have already answered, like hours or booking changes, are sent word for word. No AI is involved.", outcome: "answered", outcomes: "Answered" },
  { title: "The Agent can answer from approved knowledge", body: "If you add an Agent, it replies only from what you have published and cites it. Sensitive topics become a draft for your team to approve.", outcome: "approval", outcomes: "Answered or awaiting approval" },
  { title: "Otherwise, a person", body: "Anything unmatched or unsafe is assigned to a teammate with the whole conversation, so nobody has to ask the customer again.", outcome: "person", outcomes: "With a person" },
];

const channels: readonly { label: string; detail: string; icon: LucideIcon }[] = [
  { label: "Email", detail: "IMAP in, SMTP out", icon: Mail },
  { label: "WhatsApp", detail: "Cloud API", icon: MessageCircle },
  { label: "Website chat", detail: "One-line widget", icon: Globe },
];

/** Node centres as percentages of the diagram box; the SVG paths use the same numbers. */
const rows = [17, 50, 83] as const;
const strokeFor: Record<HandlingPath, string> = { answered: "text-success/60", approval: "text-ai/60", person: "text-warning/70" };

function Connectors() {
  return (
    <svg aria-hidden viewBox="0 0 100 100" preserveAspectRatio="none" className="pointer-events-none absolute inset-0 hidden size-full lg:block">
      {rows.map((y) => <path key={`in-${y}`} d={`M25 ${y} C37 ${y} 36 50 44 50`} fill="none" stroke="currentColor" strokeWidth="2" strokeDasharray="5 9" vectorEffect="non-scaling-stroke" className="animate-flow text-ai/45" />)}
      {bayOrder.map((path, index) => {
        const y = rows[index] ?? 50;
        return <path key={path} d={`M56 50 C64 50 63 ${y} 75 ${y}`} fill="none" stroke="currentColor" strokeWidth="2" strokeDasharray="5 9" vectorEffect="non-scaling-stroke" className={cn("animate-flow", strokeFor[path])} />;
      })}
    </svg>
  );
}

function Hub() {
  return (
    <div className="relative grid place-items-center">
      <span aria-hidden className="absolute size-28 rounded-full bg-ai-muted" />
      <span className="relative grid size-20 place-items-center rounded-2xl bg-ai text-ai-foreground shadow-pop"><Sparkle size={34} strokeWidth={1.8} aria-hidden /></span>
      <p className="relative mt-3 text-center text-sm font-semibold text-foreground">Inquiry<span className="block text-xs font-normal text-muted-foreground">one handling path</span></p>
    </div>
  );
}

export function ChannelsFlow() {
  return (
    <section id="how-it-works" className="mx-auto w-full max-w-7xl scroll-mt-24 px-4 py-16 sm:px-6 lg:py-24">
      <h2 className="max-w-[22ch] text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] text-foreground sm:text-5xl">Every channel, one inbox, one path per message.</h2>
      <p className="mt-5 max-w-[56ch] text-lg leading-relaxed text-muted-foreground">Whatever channel a message arrives on, it is saved to the shared inbox and resolved the same way: exactly one outcome, in a fixed order.</p>

      <div className="relative mt-12 grid gap-8 lg:h-[27rem] lg:grid-cols-[24%_1fr_24%] lg:gap-0">
        <Connectors />
        <ul className="relative z-10 grid gap-3 lg:grid-rows-3 lg:items-center lg:gap-0">
          {channels.map(({ label, detail, icon: Icon }) => (
            <li key={label} className="flex items-center gap-3 rounded-xl border border-border bg-card p-3 shadow-card">
              <span className="grid size-10 place-items-center rounded-lg bg-secondary text-foreground"><Icon size={19} aria-hidden /></span>
              <span><span className="block text-sm font-semibold text-foreground">{label}</span><span className="block text-xs text-muted-foreground">{detail}</span></span>
            </li>
          ))}
        </ul>
        <div className="relative z-10 grid place-items-center"><Hub /></div>
        <ul className="relative z-10 grid gap-3 lg:grid-rows-3 lg:items-center lg:gap-0">
          {bayOrder.map((path) => (
            <li key={path} className={cn("rounded-xl p-3", bays[path].field)}>
              <span className={cn("inline-block rounded-md px-2 py-0.5 text-xs font-semibold", bays[path].plate)}>{bays[path].label}</span>
              <span className="mt-1.5 block text-sm text-foreground/80">{bays[path].caption}</span>
            </li>
          ))}
        </ul>
      </div>

      <ol className="mt-16 grid gap-4 lg:grid-cols-3">
        {stages.map((stage, index) => (
          <li key={stage.title} className={cn("flex flex-col rounded-2xl p-6 lg:p-7", bays[stage.outcome].field)}>
            <span className={cn("mb-5 inline-flex w-fit items-center rounded-md px-2.5 py-1 text-xs font-semibold", bays[stage.outcome].plate)}>Step {index + 1}: {stage.outcomes}</span>
            <h3 className="font-heading text-2xl font-normal leading-tight tracking-[-0.02em] text-foreground">{stage.title}</h3>
            <p className="mt-3 text-base leading-relaxed text-foreground/80">{stage.body}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}
