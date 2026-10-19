import { Skeleton } from "./skeleton";
export function LoadingState({ label = "Loading", rows = 3 }: { label?: string; rows?: number }) { return <div className="grid gap-4" role="status" aria-label={label}><span className="sr-only">{label}</span><Skeleton className="h-8 w-1/3" />{Array.from({ length: rows }, (_, index) => <Skeleton key={index} className="h-16 w-full" />)}</div>; }
