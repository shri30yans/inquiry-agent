import type { ReactNode } from "react";
import { AlertTriangle, Loader2 } from "lucide-react";
import { Button } from "./Button";
import { cn } from "@/shared/lib/cn";

interface EmptyStateProps {
  icon?: ReactNode;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
}

/** An empty screen is an invitation to act: say what belongs here and how to add it. */
export function EmptyState({ icon, title, description, action }: EmptyStateProps) {
  return (
    <div className="mx-auto grid max-w-[420px] justify-items-center gap-2 px-6 py-10 text-center">
      {icon ? <div className="mb-1 grid size-10 place-items-center rounded-full bg-accent text-primary">{icon}</div> : null}
      <h3 className="text-base font-semibold">{title}</h3>
      {description ? <p className="text-sm leading-relaxed text-muted-foreground">{description}</p> : null}
      {action ? <div className="mt-3">{action}</div> : null}
    </div>
  );
}

interface ErrorStateProps {
  error: unknown;
  onRetry?: () => void;
}

export function ErrorState({ error, onRetry }: ErrorStateProps) {
  return (
    <div className="mx-auto grid max-w-[420px] justify-items-center gap-2 px-6 py-10 text-center" role="alert">
      <div className="mb-1 grid size-10 place-items-center rounded-full bg-destructive/10 text-destructive">
        <AlertTriangle size={20} aria-hidden />
      </div>
      <h3 className="text-base font-semibold">This could not be loaded</h3>
      <p className="text-sm leading-relaxed text-muted-foreground">{errorText(error)}</p>
      {onRetry ? (
        <div className="mt-3">
          <Button onClick={onRetry}>Try again</Button>
        </div>
      ) : null}
    </div>
  );
}

export function LoadingState({ label = "Loading" }: { label?: string }) {
  return (
    <div className="mx-auto grid max-w-[420px] justify-items-center gap-2 px-6 py-10 text-center" role="status">
      <Loader2 className={cn("size-5 animate-spin text-primary", "motion-reduce:animate-none")} aria-hidden />
      <p className="text-sm leading-relaxed text-muted-foreground">{label}…</p>
    </div>
  );
}

export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : "Something went wrong.";
}
