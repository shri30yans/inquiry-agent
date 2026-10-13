import { ExternalLink } from "lucide-react";
import { dateTime } from "@/shared/lib/format";
import { Badge } from "@/shared/ui/Badge";
import type { KnowledgeItem } from "./api";
import { isExpired, kindLabels, statusLabels, statusTones } from "./describe";
import { KnowledgeActions } from "./KnowledgeActions";
import type { FormTarget } from "./KnowledgeFormDialog";
import { versionContext, type VersionContext } from "./versions";
import styles from "./KnowledgeCard.module.css";

interface KnowledgeCardProps {
  item: KnowledgeItem;
  items: KnowledgeItem[];
  canManage: boolean;
  onOpenForm: (target: FormTarget) => void;
}

export function KnowledgeCard({ item, items, canManage, onOpenForm }: KnowledgeCardProps) {
  const context = versionContext(items, item);
  const expired = isExpired(item);
  return (
    <li className={styles.card}>
      <div className={styles.content}>
        <div className={styles.meta}>
          <span className={styles.kind}>{kindLabels[item.kind]}</span>
          <Badge tone={statusTones[item.status]}>{statusLabels[item.status]}</Badge>
          {expired && item.status !== "archived" ? <Badge tone="warning">Expired</Badge> : null}
          <span className={styles.version}>v{item.version}</span>
        </div>
        <h2 className={styles.title}>{item.title}</h2>
        <p className={styles.body}>{item.body}</p>
        <div className={styles.foot}>
          <Source item={item} />
          {item.expires_at ? <span>{expired ? "Expired" : "Expires"} {dateTime(item.expires_at)}</span> : null}
          {item.status === "published" && item.approved_at ? <span>Published {dateTime(item.approved_at)}</span> : null}
          <VersionNote item={item} context={context} />
        </div>
        {item.tags.length ? (
          <ul className={styles.tags} aria-label="Tags">
            {item.tags.map((tag) => (
              <li key={tag}>{tag}</li>
            ))}
          </ul>
        ) : null}
      </div>
      {canManage ? <KnowledgeActions item={item} context={context} expired={expired} onOpenForm={onOpenForm} /> : null}
    </li>
  );
}

function Source({ item }: { item: KnowledgeItem }) {
  if (item.source_url) {
    return (
      <a href={item.source_url} target="_blank" rel="noopener noreferrer" className={styles.source}>
        {item.source_label || "Open source"} <ExternalLink size={13} aria-hidden />
        <span className="visually-hidden"> (opens in a new tab)</span>
      </a>
    );
  }
  return <span>{item.source_label || "No source given"}</span>;
}

function VersionNote({ item, context }: { item: KnowledgeItem; context: VersionContext }) {
  if (item.status === "draft" && context.published) return <span>Replaces published v{context.published.version} when published</span>;
  if (context.next?.status === "draft") return <span>Draft v{context.next.version} in review</span>;
  if (item.status === "archived" && context.next?.status === "published") return <span>Replaced by v{context.next.version}</span>;
  if (context.previous) return <span>Updated from v{context.previous.version}</span>;
  return null;
}
