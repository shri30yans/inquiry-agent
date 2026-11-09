import { ArrowRight } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { LOGIN_PATH, SIGNUP_PATH } from "@/shared/marketing/paths";
import { Wordmark } from "@/shared/marketing/public-header";

export function ClosingCta() {
  return (
    <section className="mx-auto w-full max-w-7xl px-4 pb-16 sm:px-6 lg:pb-24">
      <div className="rounded-3xl bg-ai px-6 py-14 text-ai-foreground sm:px-12 lg:py-20">
        <h2 className="max-w-[18ch] text-balance font-heading text-4xl font-normal leading-[1.04] tracking-[-0.035em] sm:text-5xl">Give every customer message a next step.</h2>
        <p className="mt-4 max-w-[48ch] text-lg leading-relaxed opacity-90">Connect a channel, add your first answers, and test the Agent before anyone talks to it.</p>
        <div className="mt-8 flex flex-wrap items-center gap-3">
          <Button asChild size="lg" variant="secondary" className="rounded-full px-6"><a href={SIGNUP_PATH}>Get started <ArrowRight size={16} aria-hidden /></a></Button>
          <a href={LOGIN_PATH} className="rounded-full px-4 py-2 text-sm font-medium underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">Sign in</a>
        </div>
      </div>
    </section>
  );
}

export function LandingFooter() {
  return (
    <footer className="border-t border-border">
      <div className="mx-auto flex w-full max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-8 text-sm text-muted-foreground sm:px-6">
        <Wordmark />
        <nav aria-label="Footer" className="flex flex-wrap gap-x-6 gap-y-2">
          <a href="#how-it-works" className="hover:text-foreground">How it works</a>
          <a href="#install" className="hover:text-foreground">Install</a>
          <a href="#faq" className="hover:text-foreground">FAQ</a>
          <a href={LOGIN_PATH} className="hover:text-foreground">Sign in</a>
        </nav>
        <span>Conversations on this page are illustrative.</span>
      </div>
    </footer>
  );
}
