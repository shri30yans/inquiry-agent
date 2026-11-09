import { BookOpen } from "lucide-react";
import { useSearchParams } from "react-router";
import { Button } from "@/shared/ui/button";
import { EmptyState } from "@/shared/ui/empty-state";
import { Card } from "@/shared/ui/card";
import type { KnowledgeList } from "./api";
import { applyFilters, DEFAULT_FILTERS, hasActiveFilters, parseFilters, writeFilters, type KnowledgeFilters } from "./filters";
import { KnowledgeCard } from "./KnowledgeCard";
import type { FormTarget } from "./KnowledgeFormDialog";
import { KnowledgeSummary } from "./KnowledgeSummary";
import { KnowledgeToolbar } from "./KnowledgeToolbar";

export function KnowledgeLibrary({ list, onOpenForm }: { list: KnowledgeList; onOpenForm: (target: FormTarget) => void }) {
  const [params, setParams] = useSearchParams();
  const filters = parseFilters(params);
  const setFilters = (next: KnowledgeFilters) => { setParams(writeFilters(params, next), { replace: true }); };
  const visible = applyFilters(list.items, filters);
  if (!list.items.length) return <EmptyState icon={<BookOpen size={20} aria-hidden />} title="Your approved facts start here" description={list.can_manage ? "Add a verified answer, policy, price or service detail. It stays a private draft until you publish it." : "An admin can add verified information here for the reply assistant to cite."} action={list.can_manage ? <Button onClick={() => { onOpenForm({ mode: "create" }); }}>Add your first fact</Button> : null} />;
  return <div className="grid gap-5"><KnowledgeSummary items={list.items} /><Card><KnowledgeToolbar items={list.items} filters={filters} onChange={setFilters} /><p className="sr-only" aria-live="polite">{visible.length} of {list.items.length} shown</p>{visible.length ? <ul className="divide-y divide-border">{visible.map((item) => <KnowledgeCard key={item.id} item={item} items={list.items} canManage={list.can_manage} onOpenForm={onOpenForm} />)}</ul> : <div className="p-4"><EmptyState title="No matching knowledge" description="Try a different search, or clear the filters to see everything." action={hasActiveFilters(filters) ? <Button variant="outline" onClick={() => { setFilters(DEFAULT_FILTERS); }}>Clear filters</Button> : null} /></div>}</Card></div>;
}
