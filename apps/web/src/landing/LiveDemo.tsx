import { Check, Minus, Pause, Play } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { Button } from "@/shared/ui/button";
import { cn } from "@/shared/lib/cn";
import { bays } from "./bays";
import { ChannelIcon } from "./channel-icon";
import { demoInquiries, type DemoInquiry } from "./demo-inquiries";
import { resolveMessage, type HandlingPath } from "./handling";
import { ResolutionCard } from "./ResolutionCard";
import { STAGE_COUNT, traceFor, type TraceStep } from "./trace";
import { useDemoPlayback } from "./useDemoPlayback";

const sampleIds = ["move", "first", "refund", "complaint", "under16"];
const samples = sampleIds.flatMap((id) => demoInquiries.find((item) => item.id === id) ?? []);

function StepMark({ state, revealed, path }: { state: TraceStep["state"]; revealed: boolean; path: HandlingPath }) {
  const base = "mt-0.5 grid size-6 shrink-0 place-items-center rounded-full";
  if (!revealed) return <span aria-hidden className={cn(base, "border border-dashed border-border")} />;
  if (state === "owner") {
    return (
      <motion.span aria-hidden initial={{ scale: 0.5 }} animate={{ scale: 1 }} transition={{ type: "spring", stiffness: 500, damping: 22 }} className={cn(base, bays[path].plate)}>
        <Check size={14} strokeWidth={2.6} />
      </motion.span>
    );
  }
  return <span aria-hidden className={cn(base, "bg-secondary text-muted-foreground")}><Minus size={14} /></span>;
}

function StepRow({ step, revealed, path }: { step: TraceStep; revealed: boolean; path: HandlingPath }) {
  const owns = revealed && step.state === "owner";
  return (
    <li className={cn("flex gap-3 rounded-lg px-3 py-2.5 transition-colors duration-base", owns && bays[path].field)}>
      <StepMark state={step.state} revealed={revealed} path={path} />
      <div className="min-w-0">
        <p className={cn("text-sm font-medium transition-colors duration-base", revealed ? "text-foreground" : "text-muted-foreground")}>{step.title}</p>
        <p className={cn("mt-0.5 text-sm leading-snug text-muted-foreground transition-opacity duration-base", !revealed && "opacity-0")}>{step.detail || " "}</p>
      </div>
    </li>
  );
}

function SampleButton({ inquiry, selected, onSelect }: { inquiry: DemoInquiry; selected: boolean; onSelect: () => void }) {
  return (
    <button
      type="button"
      aria-current={selected ? "true" : undefined}
      onClick={onSelect}
      className={cn(
        "flex w-64 shrink-0 items-start gap-3 rounded-lg px-3 py-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring lg:w-full",
        selected ? "bg-card shadow-card" : "hover:bg-accent",
      )}
    >
      <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-secondary text-foreground"><ChannelIcon channel={inquiry.channel} size={16} /></span>
      <span className="min-w-0">
        <span className="block truncate text-sm font-medium text-foreground">{inquiry.name}</span>
        <span className="block truncate text-sm text-muted-foreground">{inquiry.message}</span>
      </span>
    </button>
  );
}

/** The hero: pick any sample inquiry and watch it move through the product's one handling path. */
export function LiveDemo() {
  const reduced = useReducedMotion() ?? false;
  const playback = useDemoPlayback({ itemCount: samples.length, revealSteps: STAGE_COUNT + 1, reduced });
  const inquiry = samples[playback.active];
  if (!inquiry) return null;

  const resolution = resolveMessage(inquiry.message);
  const steps = traceFor(resolution);
  const PlayIcon = playback.playing ? Pause : Play;

  return (
    <section aria-label="Live example of how Inquiry handles a message" className="overflow-hidden rounded-2xl border border-border bg-card shadow-pop">
      <div className="grid lg:grid-cols-[19rem_minmax(0,1fr)]">
        <div className="border-b border-border bg-sidebar lg:border-b-0 lg:border-r">
          <div className="flex items-baseline justify-between px-4 pb-1 pt-3">
            <h2 className="text-sm font-semibold text-foreground">Inbox</h2>
            <span className="text-xs text-muted-foreground">Sample inquiries</span>
          </div>
          <ul className="flex gap-1 overflow-x-auto p-2 lg:grid lg:overflow-visible">
            {samples.map((sample, index) => (
              <li key={sample.id}><SampleButton inquiry={sample} selected={index === playback.active} onSelect={() => { playback.select(index); }} /></li>
            ))}
          </ul>
        </div>

        <div className="flex min-w-0 flex-col">
          <header className="flex items-center justify-between gap-3 border-b border-border px-4 py-2.5 sm:px-6">
            <p className="flex min-w-0 items-center gap-2 text-sm">
              <ChannelIcon channel={inquiry.channel} size={15} />
              <span className="truncate font-medium text-foreground">{inquiry.name}</span>
              <span className="truncate text-muted-foreground">on {inquiry.channel}</span>
            </p>
            {playback.reduced ? null : (
              <Button type="button" variant="ghost" size="sm" onClick={playback.togglePlaying} aria-label={playback.playing ? "Pause the example" : "Play the example"}>
                <PlayIcon size={14} aria-hidden />{playback.playing ? "Pause" : "Play"}
              </Button>
            )}
          </header>
          <div className="h-0.5 bg-border" aria-hidden>
            {playback.playing ? <div key={playback.active} className="h-full origin-left animate-tab-progress bg-ai" onAnimationEnd={playback.advance} /> : null}
          </div>

          <div className="grid gap-5 p-4 sm:p-6">
            <p className="max-w-[34rem] rounded-xl rounded-tl-sm bg-secondary px-4 py-3 text-base leading-snug text-foreground">{inquiry.message}</p>
            <ol aria-label="What Inquiry checked, in order" className="grid gap-0.5">
              {steps.map((step, index) => <StepRow key={step.id} step={step} revealed={playback.shown > index} path={resolution.path} />)}
            </ol>
            <div className="min-h-[12.5rem]" aria-live="polite">
              {playback.shown > STAGE_COUNT ? <ResolutionCard key={inquiry.id} resolution={resolution} /> : null}
            </div>
          </div>
        </div>
      </div>
      <p className="border-t border-border bg-background px-4 py-2 text-xs text-muted-foreground sm:px-6">Illustrative conversations for a fictional studio. In Inquiry, the same order runs on your own knowledge and rules.</p>
    </section>
  );
}
