import { ArrowRight, Menu, Sparkle } from "lucide-react";
import { cn } from "@/shared/lib/cn";
import { Button } from "@/shared/ui/button";
import { LOGIN_PATH, SIGNUP_PATH } from "./paths";

export const publicNav = [
  { href: "/product", label: "Product" },
  { href: "/pricing", label: "Pricing" },
  { href: "/docs", label: "Docs" },
];

const isActive = (activePath: string, href: string) => activePath === href || (href === "/product" && activePath.startsWith("/product/"));

const linkStyle = "text-sm font-medium text-muted-foreground transition-colors hover:text-foreground aria-[current=page]:text-foreground";

export function Wordmark() {
  return (
    <a href="/" aria-label="Inquiry home" className="inline-flex shrink-0 items-center gap-2.5 font-heading text-[1.35rem] font-bold tracking-[-0.055em] text-foreground">
      <span className="grid size-9 place-items-center rounded-xl bg-ai text-ai-foreground shadow-card"><Sparkle size={19} strokeWidth={2.2} aria-hidden /></span>
      Inquiry
    </a>
  );
}

interface PublicHeaderProps {
  activePath: string;
  /** The one filled action; auth pages swap it for the opposite auth route. */
  action?: { href: string; label: string };
  showSignIn?: boolean;
  /** Navigation links; the landing page passes in-page anchors. */
  nav?: readonly { href: string; label: string }[];
}

/** Brand header shared by the public site and the signed-out auth pages. */
export function PublicHeader({ activePath, action = { href: SIGNUP_PATH, label: "Get started" }, showSignIn = true, nav = publicNav }: PublicHeaderProps) {
  return (
    <header className="sticky top-0 z-20 border-b border-border/70 bg-background/90 backdrop-blur-xl">
      <div className="mx-auto flex h-[4.5rem] w-full max-w-7xl items-center gap-3 px-4 sm:px-6 md:gap-8">
        <Wordmark />
        <nav aria-label="Main navigation" className="mx-auto flex items-center gap-2 max-md:hidden">
          {nav.map((item) => <a key={item.href} href={item.href} className={cn(linkStyle, "rounded-full px-3.5 py-2 text-foreground hover:bg-accent/70 aria-[current=page]:bg-accent/70")} aria-current={isActive(activePath, item.href) ? "page" : undefined}>{item.label}</a>)}
        </nav>
        <div className="ml-auto flex items-center gap-2 md:gap-5">
          <details className="relative md:hidden">
            <summary className="flex h-9 cursor-pointer list-none items-center gap-1.5 rounded-full border border-border px-3 text-sm font-medium [&::-webkit-details-marker]:hidden"><Menu size={16} aria-hidden />Menu</summary>
            <nav aria-label="Mobile navigation" className="absolute right-0 top-full mt-2 grid min-w-48 gap-1 rounded-xl border border-border bg-popover p-2 shadow-pop">
              {nav.map((item) => <a key={item.href} href={item.href} className={cn(linkStyle, "rounded-md px-3 py-2 hover:bg-accent")} aria-current={isActive(activePath, item.href) ? "page" : undefined}>{item.label}</a>)}
              {showSignIn ? <a href={LOGIN_PATH} className={cn(linkStyle, "rounded-md px-3 py-2 hover:bg-accent")}>Sign in</a> : null}
            </nav>
          </details>
          {showSignIn ? <a href={LOGIN_PATH} className={cn(linkStyle, "max-md:hidden")}>Sign in</a> : null}
          <Button asChild className="rounded-full bg-ai px-3 text-ai-foreground shadow-card hover:bg-ai/90 sm:px-5"><a href={action.href}>{action.label} <ArrowRight size={15} aria-hidden /></a></Button>
        </div>
      </div>
    </header>
  );
}
