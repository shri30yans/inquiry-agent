import { ArrowRight } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { SIGNUP_PATH } from "@/shared/marketing/paths";
import { LiveDemo } from "./LiveDemo";

export function Hero() {
  return (
    <section className="relative isolate overflow-hidden bg-background px-4 pb-16 pt-12 sm:px-6 sm:pt-16 lg:pb-24 lg:pt-20">
      <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[34rem] bg-[radial-gradient(var(--border)_1px,transparent_1px)] [background-size:22px_22px] [mask-image:linear-gradient(to_bottom,black,transparent)]" />
      <div className="mx-auto grid w-full max-w-7xl gap-8 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:items-end lg:gap-16">
        <h1 className="text-balance font-heading text-5xl font-normal leading-[0.98] tracking-[-0.045em] text-foreground sm:text-6xl lg:text-[4.75rem]">
          Answer the repeat questions. Hand the rest to your team with the whole story.
        </h1>
        <div className="max-w-[44ch]">
          <p className="text-lg leading-relaxed text-muted-foreground">
            Inquiry replies to email, WhatsApp and website messages from answers you have approved. Anything it should not answer goes to a teammate, with the conversation attached.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-3">
            <Button asChild size="lg" className="h-12 rounded-full bg-ai px-6 text-ai-foreground shadow-card hover:bg-ai/90">
              <a href={SIGNUP_PATH}>Get started <ArrowRight size={16} aria-hidden /></a>
            </Button>
            <Button asChild size="lg" variant="outline" className="h-12 rounded-full bg-card px-6">
              <a href="#agent-test">Test an Agent</a>
            </Button>
          </div>
        </div>
      </div>
      <div className="mx-auto mt-12 w-full max-w-7xl lg:mt-16">
        <LiveDemo />
      </div>
    </section>
  );
}
