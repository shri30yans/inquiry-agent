import { Link } from "react-router";
import { SearchX } from "lucide-react";

export function NotFound() {
  return (
    <main className="grid min-h-[60dvh] place-items-center p-6">
      <section className="grid max-w-md justify-items-center gap-3 text-center" aria-labelledby="not-found-title">
        <span className="grid size-12 place-items-center rounded-full bg-muted text-muted-foreground"><SearchX size={22} aria-hidden /></span>
        <h1 id="not-found-title" className="font-heading text-2xl font-semibold tracking-tight">This page doesn&apos;t exist</h1>
        <p className="text-sm leading-relaxed text-muted-foreground">The link may be out of date, or the item was removed.</p>
        <Link className="mt-2 inline-flex min-h-10 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" to="/app">Go to Home</Link>
      </section>
    </main>
  );
}
