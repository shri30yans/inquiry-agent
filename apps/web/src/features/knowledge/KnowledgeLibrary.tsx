import { BookOpen } from "lucide-react";
import { useSearchParams } from "react-router";
import { Button } from "@/shared/ui/Button";
import { EmptyState } from "@/shared/ui/States";
import type { KnowledgeList } from "./api";
import { applyFilters, DEFAULT_FILTERS, hasActiveFilters, parseFilters, writeFilters, type KnowledgeFilters } from "./filters";
import { KnowledgeCard } from "./KnowledgeCard";
import type { FormTarget } from "./KnowledgeFormDialog";
import { KnowledgeSummary } from "./KnowledgeSummary";
import { KnowledgeToolbar } from "./KnowledgeToolbar";
import styles from "./KnowledgeLibrary.module.css";

interface KnowledgeLibraryProps {
  list: KnowledgeList;
  onOpenForm: (target: FormTarget) => void;
}

export function KnowledgeLibrary({ list, onOpenForm }: KnowledgeLibraryProps) {
  const [params, setParams] = useSearchParams();
  const filters = parseFilters(params);
  const setFilters = (next: KnowledgeFilters) => { setParams(writeFilters(params, next), { replace: true }); };
  const visible = applyFilters(list.items, filters);

  if (list.items.length === 0) {
    return (
      <EmptyState
        icon={<BookOpen size={20} aria-hidden />}
        title="Your approved facts start here"
        description={
          list.can_manage
            ? "Add a verified answer, policy, price or service detail. It stays a private draft until you publish it; then the reply assistant may cite it."
            : "An admin can add verified answers, policies and prices here for the reply assistant to cite."
        }
        action={list.can_manage ? <Button variant="primary" onClick={() => { onOpenForm({ mode: "create" }); }}>Add your first fact</Button> : null}
      />
    );
  }

  return (
    <div className={styles.library}>
      <KnowledgeSummary items={list.items} />
      <section className={styles.panel} aria-label="Knowledge library">
        <KnowledgeToolbar items={list.items} filters={filters} onChange={setFilters} />
        <p className="visually-hidden" aria-live="polite">
          {visible.length} of {list.items.length} shown
        </p>
        {visible.length ? (
          <ul className={styles.list}>
            {visible.map((item) => (
              <KnowledgeCard key={item.id} item={item} items={list.items} canManage={list.can_manage} onOpenForm={onOpenForm} />
            ))}
          </ul>
        ) : (
          <EmptyState
            title="No matching knowledge"
            description="Try a different search, or clear the filters to see everything."
            action={hasActiveFilters(filters) ? <Button onClick={() => { setFilters(DEFAULT_FILTERS); }}>Clear filters</Button> : null}
          />
        )}
      </section>
    </div>
  );
}
