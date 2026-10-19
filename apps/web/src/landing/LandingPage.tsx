import { MotionConfig } from "motion/react";
import { PublicHeader } from "@/shared/marketing/public-header";
import { AgentTester } from "./AgentTester";
import { ChannelsFlow } from "./ChannelsFlow";
import { ClosingCta, LandingFooter } from "./ClosingCta";
import { Comparison } from "./Comparison";
import { Faq } from "./Faq";
import { Features } from "./Features";
import { HandoffQueue } from "./HandoffQueue";
import { Hero } from "./Hero";
import { InstallSection } from "./InstallSection";

export const landingNav = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#features", label: "Features" },
  { href: "#agent-test", label: "Try it" },
  { href: "#install", label: "Install" },
  { href: "#faq", label: "FAQ" },
];

export function LandingPage() {
  return (
    <MotionConfig reducedMotion="user">
      <div className="min-h-screen bg-card text-foreground">
        <PublicHeader activePath="/" nav={landingNav} />
        <main>
          <Hero />
          <ChannelsFlow />
          <Features />
          <AgentTester />
          <HandoffQueue />
          <InstallSection />
          <Comparison />
          <Faq />
          <ClosingCta />
        </main>
        <LandingFooter />
      </div>
    </MotionConfig>
  );
}
