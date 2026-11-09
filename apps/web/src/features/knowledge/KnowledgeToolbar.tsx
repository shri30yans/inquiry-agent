import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { KNOWLEDGE_KINDS, type KnowledgeItem, type KnowledgeKind } from "./api";
import { kindLabels, statusLabels } from "./describe";
import { allTags, countByStatus, STATUS_FILTERS, type KnowledgeFilters, type StatusFilter } from "./filters";

interface KnowledgeToolbarProps { items: KnowledgeItem[]; filters: KnowledgeFilters; onChange: (filters: KnowledgeFilters) => void }
const statusFilterLabel = (status: StatusFilter) => status === "all" ? "All" : status === "draft" ? "Drafts" : statusLabels[status];
export function KnowledgeToolbar({ items, filters, onChange }: KnowledgeToolbarProps) {
  const counts = countByStatus(items);
  const tags = allTags(items);
  return <div className="grid gap-4 border-b border-border p-4">
    <div className="flex flex-wrap gap-2" role="group" aria-label="Filter by status">{STATUS_FILTERS.map((status) => <Button key={status} type="button" variant={filters.status === status ? "secondary" : "ghost"} aria-pressed={filters.status === status} onClick={() => { onChange({ ...filters, status }); }}>{statusFilterLabel(status)} <span className="text-xs text-muted-foreground">{counts[status]}</span></Button>)}</div>
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3"><div className="grid gap-2"><Label htmlFor="knowledge-search">Search</Label><Input id="knowledge-search" type="search" placeholder="Titles, answers, sources and tags" value={filters.query} onChange={(event) => { onChange({ ...filters, query: event.target.value }); }} /></div><FieldSelect label="Type" value={filters.kind} onChange={(value) => { onChange({ ...filters, kind: value as KnowledgeKind | "all" }); }}><option value="all">All types</option>{KNOWLEDGE_KINDS.map((kind) => <option key={kind} value={kind}>{kindLabels[kind]}</option>)}</FieldSelect>{tags.length ? <FieldSelect label="Tag" value={filters.tag} onChange={(tag) => { onChange({ ...filters, tag }); }}><option value="">All tags</option>{tags.map((tag) => <option key={tag} value={tag}>{tag}</option>)}</FieldSelect> : null}</div>
  </div>;
}
function FieldSelect({ label, value, onChange, children }: { label: string; value: string; onChange: (value: string) => void; children: ReactNode }) { const id = `knowledge-${label.toLowerCase()}`; return <div className="grid gap-2"><Label htmlFor={id}>{label}</Label><select id={id} value={value} onChange={(event) => { onChange(event.target.value); }} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">{children}</select></div>; }
import type { ReactNode } from "react";
