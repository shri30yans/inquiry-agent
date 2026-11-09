import { useMemo } from "react";
import { useNavigate } from "react-router";
import { LayoutGrid, List, Plus, Search } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { Input } from "@/shared/ui/input";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { useMembers, memberName } from "@/features/members/api";
import { SavedViewsMenu } from "@/features/saved-views/SavedViewsMenu";
import { useLeads, useUpdateLead } from "./api";
import { LeadFormDialog } from "./LeadFormDialog";
import { STAGES, stageLabel } from "./stages";
import { filtersToView, NEW_LEAD } from "./pipelineParams";
import { usePipelineParams } from "./usePipelineParams";
import { formatMoney } from "./money";

export function PipelinePage() {
  const params = usePipelineParams();
  const query = useLeads(params.filters);
  const members = useMembers();
  const update = useUpdateLead();
  const navigate = useNavigate();
  const leads = query.data ?? [];
  const selected = leads.find((lead) => lead.id === params.openLead);
  const memberNames = useMemo(() => new Map((members.data ?? []).map((member) => [member.id, memberName(member)])), [members.data]);
  const setOpenLead = (id: string) => { void navigate({ search: params.leadSearch(id) }); };

  return <main className="mx-auto flex min-h-0 w-full max-w-[1600px] flex-1 flex-col gap-5 overflow-auto px-4 py-6 sm:px-8 lg:px-12">
    <PageHeader title="Leads" description="Track opportunities, owners and follow-up dates." actions={<Button onClick={() => { setOpenLead(NEW_LEAD); }}><Plus />New lead</Button>} />
    <div className="flex flex-wrap items-center justify-between gap-3">
      <SavedViewsMenu scope="pipeline" filters={filtersToView(params.filters)} isActive={(view) => view.id === params.viewId} summary="the current lead filters" onApply={params.applyView} onSaved={params.markViewSaved} onDeleted={() => { params.applyView(null); }} />
      <Tabs value={params.layout} onValueChange={(value) => { params.setLayout(value === "list" ? "list" : "board"); }}><TabsList aria-label="Pipeline layout"><TabsTrigger value="board" aria-label="Board view"><LayoutGrid className="size-4" /></TabsTrigger><TabsTrigger value="list" aria-label="List view"><List className="size-4" /></TabsTrigger></TabsList></Tabs>
    </div>
    <PipelineFilters filters={params.filters} onChange={params.setFilters} members={members.data ?? []} />
    {query.isPending ? <LoadingState label="Loading leads" /> : query.isError ? <ErrorState title="Leads could not be loaded" error={query.error} onRetry={() => { void query.refetch(); }} /> : leads.length === 0 ? <EmptyState title="No leads match these filters" description="Clear filters or add a lead to start tracking opportunities." action={<Button onClick={() => { setOpenLead(NEW_LEAD); }}><Plus />New lead</Button>} /> : params.layout === "board" ? <Board leads={leads} members={memberNames} onOpen={setOpenLead} onMove={(lead, stage) => { update.mutate({ lead, update: { stage, expected_updated_at: lead.updated_at } }); }} /> : <LeadTable leads={leads} members={memberNames} onOpen={setOpenLead} />}
    {update.isError && <p role="alert" className="text-sm text-destructive">{update.error.message}</p>}
    {params.openLead && <LeadFormDialog openLead={params.openLead} lead={selected} onClose={() => { params.setOpenLead(""); }} />}
  </main>;
}

function PipelineFilters({ filters, onChange, members }: { filters: ReturnType<typeof usePipelineParams>["filters"]; onChange: (change: Partial<typeof filters>) => void; members: { id: string; display_name: string; email: string }[] }) {
  return <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
    <label className="relative"><span className="sr-only">Search leads</span><Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden /><Input className="pl-9" value={filters.query} placeholder="Search leads" onChange={(event) => { onChange({ query: event.target.value }); }} /></label>
    <Select value={filters.stage || "any"} onValueChange={(value) => { onChange({ stage: value === "any" ? "" : value as typeof filters.stage }); }}><SelectTrigger aria-label="Filter by stage"><SelectValue placeholder="Any stage" /></SelectTrigger><SelectContent><SelectItem value="any">Any stage</SelectItem>{STAGES.map((stage) => <SelectItem key={stage.id} value={stage.id}>{stage.label}</SelectItem>)}</SelectContent></Select>
    <Select value={filters.owner || "any"} onValueChange={(value) => { onChange({ owner: value === "any" ? "" : value }); }}><SelectTrigger aria-label="Filter by owner"><SelectValue placeholder="Any owner" /></SelectTrigger><SelectContent><SelectItem value="any">Any owner</SelectItem><SelectItem value="unassigned">Unassigned</SelectItem>{members.map((member) => <SelectItem key={member.id} value={member.id}>{memberName(member)}</SelectItem>)}</SelectContent></Select>
    <Input aria-label="Currency code" maxLength={3} placeholder="Currency, e.g. USD" value={filters.currency} onChange={(event) => { onChange({ currency: event.target.value.toUpperCase() }); }} />
  </div>;
}

function Board({ leads, members, onOpen, onMove }: { leads: import("./api").Lead[]; members: Map<string, string>; onOpen: (id: string) => void; onMove: (lead: import("./api").Lead, stage: import("./api").LeadStage) => void }) {
  return <div className="grid min-h-0 gap-3 overflow-x-auto pb-3 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-6">{STAGES.map((stage) => {
    const items = leads.filter((lead) => lead.stage === stage.id);
    return <section key={stage.id} aria-label={`${stage.label}, ${items.length} leads`} className="min-w-[250px] rounded-lg border border-border bg-muted/50 p-3"><header className="mb-3 flex items-center justify-between"><div><h2 className="font-semibold">{stage.label}</h2><p className="text-xs text-muted-foreground">{items.length} leads</p></div></header><div className="grid gap-2">{items.map((lead) => <Card key={lead.id} className="gap-3 py-3"><CardHeader className="px-3"><CardTitle className="text-sm"><button type="button" className="text-left hover:underline focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" onClick={() => { onOpen(lead.id); }}>{lead.title}</button></CardTitle><p className="text-xs text-muted-foreground">{lead.contact_name || lead.company || "No contact"}</p></CardHeader><CardContent className="grid gap-2 px-3 text-xs text-muted-foreground"><span>{lead.value_minor == null ? "Value not set" : formatMoney(lead.value_minor, lead.currency)}</span><span>{lead.follow_up_at ? `Follow up ${new Date(lead.follow_up_at).toLocaleDateString()}` : "No follow-up date"}</span><span>{lead.owner_user_id ? members.get(lead.owner_user_id) ?? lead.owner_name : "Unassigned"}</span><Select value={lead.stage} onValueChange={(value) => { onMove(lead, value as typeof lead.stage); }}><SelectTrigger aria-label={`Move ${lead.title} to stage`} className="h-8"><SelectValue /></SelectTrigger><SelectContent>{STAGES.map((option) => <SelectItem key={option.id} value={option.id}>{option.label}</SelectItem>)}</SelectContent></Select></CardContent></Card>)}</div></section>;
  })}</div>;
}

function LeadTable({ leads, members, onOpen }: { leads: import("./api").Lead[]; members: Map<string, string>; onOpen: (id: string) => void }) {
  return <div className="overflow-auto rounded-lg border border-border bg-card"><Table><TableHeader><TableRow><TableHead>Lead</TableHead><TableHead>Stage</TableHead><TableHead>Owner</TableHead><TableHead>Value</TableHead><TableHead>Next follow-up</TableHead></TableRow></TableHeader><TableBody>{leads.map((lead) => <TableRow key={lead.id}><TableCell><Button variant="link" className="h-auto p-0" onClick={() => { onOpen(lead.id); }}>{lead.title}</Button><p className="text-xs text-muted-foreground">{lead.contact_name || lead.company || "No contact"}</p></TableCell><TableCell>{stageLabel(lead.stage)}</TableCell><TableCell>{lead.owner_user_id ? members.get(lead.owner_user_id) ?? lead.owner_name : "Unassigned"}</TableCell><TableCell>{lead.value_minor == null ? "—" : formatMoney(lead.value_minor, lead.currency)}</TableCell><TableCell>{lead.follow_up_at ? new Date(lead.follow_up_at).toLocaleDateString() : "—"}</TableCell></TableRow>)}</TableBody></Table></div>;
}
