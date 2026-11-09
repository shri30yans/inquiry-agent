import { isCitable, isExpired } from "./describe";
import type { KnowledgeItem } from "./api";
import { Stat } from "@/shared/ui/stat";

export function KnowledgeSummary({ items }: { items: KnowledgeItem[] }) {
  const now = new Date();
  const citable = items.filter((item) => isCitable(item, now)).length;
  const drafts = items.filter((item) => item.status === "draft").length;
  const needsReview = items.filter((item) => item.status === "needs_review").length;
  const expired = items.filter((item) => item.status === "published" && isExpired(item, now)).length;
  return <section aria-label="Knowledge summary" className="grid gap-3"><div className="grid gap-3 sm:grid-cols-3"><Stat label="Available to assistant" value={citable} /><Stat label="Drafts to review" value={drafts} /><Stat label="Needs review" value={needsReview} /></div><p className="text-xs text-muted-foreground">Published facts past their review date or expiry are not cited in new drafts. Existing reply drafts keep the facts they cited.</p>{expired ? <p className="text-xs text-muted-foreground">{expired} published {expired === 1 ? "fact is" : "facts are"} expired. Update the expiry date in a new version to use them again.</p> : null}</section>;
}
