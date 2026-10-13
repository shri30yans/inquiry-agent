import { SelectField, TextField } from "@/shared/ui/Field";
import { KNOWLEDGE_KINDS, type KnowledgeItem, type KnowledgeKind } from "./api";
import { kindLabels, statusLabels } from "./describe";
import { allTags, countByStatus, STATUS_FILTERS, type KnowledgeFilters, type StatusFilter } from "./filters";
import styles from "./KnowledgeToolbar.module.css";

interface KnowledgeToolbarProps {
  items: KnowledgeItem[];
  filters: KnowledgeFilters;
  onChange: (filters: KnowledgeFilters) => void;
}

const statusFilterLabel = (status: StatusFilter) => (status === "all" ? "All" : status === "draft" ? "Drafts" : statusLabels[status]);

export function KnowledgeToolbar({ items, filters, onChange }: KnowledgeToolbarProps) {
  const counts = countByStatus(items);
  const tags = allTags(items);
  return (
    <div className={styles.toolbar}>
      <div className={styles.statuses} role="group" aria-label="Filter by status">
        {STATUS_FILTERS.map((status) => (
          <button
            key={status}
            type="button"
            className={styles.status}
            aria-pressed={filters.status === status}
            onClick={() => { onChange({ ...filters, status }); }}
          >
            {statusFilterLabel(status)}
            <span className={styles.count}>{counts[status]}</span>
          </button>
        ))}
      </div>
      <div className={styles.fields}>
        <TextField
          label="Search"
          type="search"
          placeholder="Titles, answers, sources and tags"
          value={filters.query}
          onChange={(event) => { onChange({ ...filters, query: event.target.value }); }}
        />
        <SelectField label="Type" value={filters.kind} onChange={(event) => { onChange({ ...filters, kind: event.target.value as KnowledgeKind | "all" }); }}>
          <option value="all">All types</option>
          {KNOWLEDGE_KINDS.map((kind) => (
            <option key={kind} value={kind}>
              {kindLabels[kind]}
            </option>
          ))}
        </SelectField>
        {tags.length ? (
          <SelectField label="Tag" value={filters.tag} onChange={(event) => { onChange({ ...filters, tag: event.target.value }); }}>
            <option value="">All tags</option>
            {tags.map((tag) => (
              <option key={tag} value={tag}>
                {tag}
              </option>
            ))}
          </SelectField>
        ) : null}
      </div>
    </div>
  );
}
