import { describeConnectionFailure } from "./connectionError";

/** Announces why saving or verifying a connection failed, with a remedy when one is known. */
export function ConnectionErrorMessage({ message }: { message: string }) {
  const { remedy, detail } = describeConnectionFailure(message);
  return (
    <div className="grid gap-1 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm font-medium text-destructive" role="alert">
      <p>{remedy}</p>
      {detail ? <p className="break-words font-normal text-secondary-foreground">Server response: {detail}</p> : null}
    </div>
  );
}
