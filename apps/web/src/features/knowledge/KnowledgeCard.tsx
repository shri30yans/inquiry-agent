import { ExternalLink } from "lucide-react";
import { dateTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/badge";
import type { KnowledgeItem } from "./api";
import { isExpired, kindLabels, statusLabels, statusTones } from "./describe";
import { KnowledgeActions } from "./KnowledgeActions";
import type { FormTarget } from "./KnowledgeFormDialog";
import { versionContext, type VersionContext } from "./versions";

export function KnowledgeCard({ item, items, canManage, onOpenForm }: { item: KnowledgeItem; items: KnowledgeItem[]; canManage: boolean; onOpenForm: (target: FormTarget) => void }) {
  const context = versionContext(items, item);
  const expired = isExpired(item);
  return <li className="grid gap-4 p-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:p-5">
    <div className="grid content-start gap-3"><div className="flex flex-wrap items-center gap-2"><span className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{kindLabels[item.kind]}</span><Badge variant={statusTones[item.status]}>{statusLabels[item.status]}</Badge>{expired && item.status !== "archived" ? <Badge variant="destructive">Expired</Badge> : null}<span className="text-xs text-muted-foreground">v{item.version}</span></div><h2 className="text-lg font-semibold">{item.title}</h2><p className="whitespace-pre-wrap text-sm text-muted-foreground">{item.body}</p><div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground"><Source item={item} />{item.review_by ? <span>Review by {dateTime(item.review_by)}</span> : null}{item.expires_at ? <span>{expired ? "Expired" : "Expires"} {dateTime(item.expires_at)}</span> : null}{item.status === "published" && item.approved_at ? <span>Published {dateTime(item.approved_at)}</span> : null}<VersionNote item={item} context={context} /></div>{item.tags.length ? <ul className="flex flex-wrap gap-2" aria-label="Tags">{item.tags.map((tag) => <li key={tag} className="rounded-full bg-muted px-2 py-1 text-xs text-muted-foreground">{tag}</li>)}</ul> : null}</div>
    {canManage ? <KnowledgeActions item={item} context={context} expired={expired} onOpenForm={onOpenForm} /> : null}
  </li>;
}
function Source({ item }: { item: KnowledgeItem }) { return item.source_url ? <a href={item.source_url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-primary underline-offset-4 hover:underline">{item.source_label || "Open source"}<ExternalLink size={13} aria-hidden /><span className="sr-only"> (opens in a new tab)</span></a> : <span>{item.source_label || "No source given"}</span>; }
function VersionNote({ item, context }: { item: KnowledgeItem; context: VersionContext }) { if (item.status === "draft" && context.published) return <span>Replaces published v{context.published.version} when published</span>; if (context.next?.status === "draft") return <span>Draft v{context.next.version} in review</span>; if (item.status === "archived" && context.next?.status === "published") return <span>Replaced by v{context.next.version}</span>; if (context.previous) return <span>Updated from v{context.previous.version}</span>; return null; }
