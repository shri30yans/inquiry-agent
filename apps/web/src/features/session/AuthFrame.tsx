import { useId, type ReactNode } from "react";
import { useLocation } from "react-router";
import { PublicHeader } from "@/shared/marketing/public-header";

/** Shared layout for sign-in, invitations and account recovery. */
export function AuthFrame({ title, lead, children }: { title: string; lead: string; children?: ReactNode }) {
  const titleId = useId();
  const { pathname } = useLocation();
  const action = pathname === "/app/login"
    ? { href: "/app/signup", label: "Create account" }
    : { href: "/app/login", label: "Sign in" };
  return (
    <div className="grid min-h-dvh grid-rows-[auto_1fr] bg-background">
      <PublicHeader activePath={pathname} action={action} showSignIn={false} />
      <main className="grid place-items-center px-4 py-8">
        <section className="w-full max-w-[420px] rounded-xl border border-border bg-card p-6 text-card-foreground shadow-sm sm:p-8" aria-labelledby={titleId}>
          <h1 className="font-heading text-2xl font-semibold tracking-tight" id={titleId}>{title}</h1>
          <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{lead}</p>
          {children}
        </section>
      </main>
    </div>
  );
}
