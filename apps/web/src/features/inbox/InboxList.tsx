import { useState, type ReactNode, type RefObject } from "react";
import { Keyboard, Search, SlidersHorizontal, X } from "lucide-react";
import { Link } from "react-router";
import { useMembers, memberName } from "@/features/members/api";
import { useSession } from "@/features/session/useSession";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Checkbox } from "@/shared/ui/checkbox";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { LoadingState } from "@/shared/ui/loading-state";
import { Popover, PopoverContent, PopoverTrigger } from "@/shared/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { SavedViewsMenu } from "@/features/saved-views/SavedViewsMenu";
import { initials, relativeTime } from "@/shared/lib/format";
import { useConversations } from "./queries";
import { emptyListTitle, statusTabs } from "./labels";
import { TAG_MAX_LENGTH, emptyFilters, filtersFromSavedView, filtersToSavedView, hasRefinements, panelFilterCount, sameFilters, type InboxFilters } from "./filters";
import type { ConversationSummary } from "./api";

export function InboxList({ filters, selectedId, hrefFor, onFiltersChange, searchRef, onOpenHelp }: {
  filters: InboxFilters; selectedId: string; hrefFor: (id: string) => string;
  onFiltersChange: (filters: InboxFilters, options?: { replace?: boolean }) => void; searchRef: RefObject<HTMLInputElement | null>; onOpenHelp: () => void;
}) {
  const query = useConversations(filters);
  const members = useMembers();
  const session = useSession();
  const currentUserId = session.data?.user.id;
  const conversations = query.data ?? [];
  const [filtersOpen, setFiltersOpen] = useState(false);
  const activeFilterCount = panelFilterCount(filters);
  const refined = hasRefinements(filters);
  const change = (update: Partial<InboxFilters>, options?: { replace?: boolean }) => { onFiltersChange({ ...filters, ...update }, options); };
  const assignee = members.data?.find((member) => member.id === filters.assignee);
  const assigneeLabel = filters.assignee === "unassigned" ? "Unassigned" : filters.assignee === currentUserId ? "Me" : assignee ? memberName(assignee) : "Teammate";
  const otherMembers = members.data?.filter((member) => member.id !== currentUserId) ?? [];
  const activeFilters: { key: string; label: string; clear: Partial<InboxFilters> }[] = [];
  if (filters.channel) activeFilters.push({ key: "channel", label: `Channel: ${filters.channel}`, clear: { channel: "" } });
  if (filters.assignee) activeFilters.push({ key: "assignee", label: `Assignee: ${assigneeLabel}`, clear: { assignee: "" } });
  if (filters.priority) activeFilters.push({ key: "priority", label: `Priority: ${filters.priority}`, clear: { priority: "" } });
  if (filters.tag) activeFilters.push({ key: "tag", label: `Tag: ${filters.tag}`, clear: { tag: "" } });
  if (filters.unread) activeFilters.push({ key: "unread", label: "Unread only", clear: { unread: false } });
  if (filters.sort === "priority") activeFilters.push({ key: "sort", label: "Sort: Priority", clear: { sort: "recent" } });

  return <div className="flex min-h-0 flex-1 flex-col">
    <header className="border-b border-border px-4 pb-3 pt-4">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h2 className="font-heading text-lg font-semibold tracking-tight">Conversations</h2>
        <div className="flex min-w-0 items-center gap-0.5">
          <SavedViewsMenu scope="inbox" filters={filtersToSavedView(filters)} isActive={(view) => sameFilters(filtersFromSavedView(view.filters), filters)} summary="the current conversation filters" onApply={(view) => { onFiltersChange(view ? filtersFromSavedView(view.filters) : emptyFilters); }} />
          <Popover open={filtersOpen} onOpenChange={setFiltersOpen}>
            <PopoverTrigger asChild>
              <Button variant={activeFilterCount > 0 ? "secondary" : "ghost"} size="icon" className="relative size-8 text-muted-foreground" aria-label={activeFilterCount > 0 ? `Filters, ${activeFilterCount} active` : "Filters"}>
                <SlidersHorizontal size={15} aria-hidden />
                {activeFilterCount > 0 && <span className="absolute -right-0.5 -top-0.5 grid size-3.5 place-items-center rounded-full bg-primary text-[9px] font-semibold text-primary-foreground" aria-hidden>{activeFilterCount}</span>}
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="grid w-72 gap-3">
              <div className="flex items-center justify-between">
                <p className="text-sm font-semibold">Filters</p>
                {refined && <Button variant="ghost" size="sm" className="h-7 px-2 text-xs" onClick={() => { onFiltersChange(emptyFilters); setFiltersOpen(false); }}>Clear all</Button>}
              </div>
              <Field label="Channel">
                <Select value={filters.channel || "any"} onValueChange={(value) => { change({ channel: value === "any" ? "" : value as InboxFilters["channel"] }); }}>
                  <SelectTrigger aria-label="Filter by channel"><SelectValue placeholder="Any channel" /></SelectTrigger>
                  <SelectContent><SelectItem value="any">Any channel</SelectItem><SelectItem value="website">Website</SelectItem><SelectItem value="email">Email</SelectItem><SelectItem value="whatsapp">WhatsApp</SelectItem></SelectContent>
                </Select>
              </Field>
              <Field label="Assignee">
                <Select value={filters.assignee || "any"} onValueChange={(value) => { change({ assignee: value === "any" ? "" : value }); }}>
                  <SelectTrigger aria-label="Filter by assignee"><SelectValue placeholder="Anyone" /></SelectTrigger>
                  <SelectContent><SelectItem value="any">Anyone</SelectItem>{currentUserId && <SelectItem value={currentUserId}>Assigned to me</SelectItem>}<SelectItem value="unassigned">Unassigned</SelectItem>{otherMembers.map((member) => <SelectItem key={member.id} value={member.id}>{memberName(member)}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <div className="grid grid-cols-2 gap-2">
                <Field label="Priority">
                  <Select value={filters.priority || "any"} onValueChange={(value) => { change({ priority: value === "any" ? "" : value as InboxFilters["priority"] }); }}>
                    <SelectTrigger aria-label="Filter by priority"><SelectValue placeholder="Any" /></SelectTrigger>
                    <SelectContent><SelectItem value="any">Any priority</SelectItem>{(["urgent", "high", "normal", "low"] as const).map((priority) => <SelectItem key={priority} value={priority}>{priority}</SelectItem>)}</SelectContent>
                  </Select>
                </Field>
                <Field label="Sort by">
                  <Select value={filters.sort} onValueChange={(value) => { change({ sort: value === "priority" ? "priority" : "recent" }); }}>
                    <SelectTrigger aria-label="Sort conversations"><SelectValue /></SelectTrigger>
                    <SelectContent><SelectItem value="recent">Most recent</SelectItem><SelectItem value="priority">Priority</SelectItem></SelectContent>
                  </Select>
                </Field>
              </div>
              <Field label="Tag">
                <Input aria-label="Filter by tag" placeholder="Filter by tag" value={filters.tag} maxLength={TAG_MAX_LENGTH} onChange={(event) => { change({ tag: event.target.value }, { replace: true }); }} />
              </Field>
              <label className="flex min-h-9 items-center gap-2 text-sm"><Checkbox checked={filters.unread} onCheckedChange={(checked) => { change({ unread: checked === true }); }} />Unread only</label>
            </PopoverContent>
          </Popover>
          <Button variant="ghost" size="icon" className="size-8 text-muted-foreground" aria-label="Keyboard shortcuts" onClick={onOpenHelp}><Keyboard size={16} aria-hidden /></Button>
        </div>
      </div>
      <div className="relative">
        <Search size={15} aria-hidden className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted-foreground" />
        <Input ref={searchRef} type="search" aria-label="Search conversations" placeholder="Search conversations" value={filters.query} onChange={(event) => { change({ query: event.target.value }, { replace: true }); }} className="h-9 rounded-lg border-border bg-background pl-8" />
      </div>
    </header>

    {activeFilters.length > 0 && <div role="group" aria-label="Active filters" className="flex items-center gap-1.5 border-b border-border px-3 py-2">
      <div className="flex min-w-0 flex-wrap gap-1.5">{activeFilters.map((filter) => <Button key={filter.key} variant="secondary" size="sm" className="h-7 rounded-full px-2 text-xs" onClick={() => { change(filter.clear); }} aria-label={`Remove ${filter.label} filter`}>{filter.label}<X size={12} aria-hidden /></Button>)}</div>
      <Button variant="ghost" size="sm" className="ml-auto h-7 shrink-0 px-2 text-xs text-muted-foreground" onClick={() => { onFiltersChange(emptyFilters); }}>Clear all</Button>
    </div>}

    <Tabs value={filters.status} onValueChange={(value) => { change({ status: value as InboxFilters["status"] }); }}>
      <TabsList aria-label="Conversation status" className="h-auto w-full justify-start gap-1 overflow-x-auto rounded-none border-b border-border bg-background px-3 py-1.5">
        {statusTabs.map((tab) => <TabsTrigger key={tab.value} value={tab.value} className="shrink-0 rounded-md px-2.5 py-1.5 text-xs">{tab.label}</TabsTrigger>)}
      </TabsList>
    </Tabs>

    <div className="min-h-0 flex-1 overflow-y-auto p-2" aria-live="polite">
      {query.isPending ? <LoadingState label="Loading conversations" rows={4} /> : query.isError ? <ErrorState title="Conversations could not be loaded" error={query.error} onRetry={() => { void query.refetch(); }} /> : conversations.length === 0 ? <EmptyState title={emptyListTitle(filters.status, refined)} description="Try a different filter or search term." /> : <ul className="grid gap-1">{conversations.map((conversation) => <li key={conversation.id}><ConversationRow conversation={conversation} href={hrefFor(conversation.id)} selected={conversation.id === selectedId} /></li>)}</ul>}
    </div>
    {members.isError && <p className="border-t border-border px-3 py-2 text-xs text-muted-foreground">Teammate filters could not be loaded.</p>}
  </div>;
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <div className="grid gap-1.5"><Label className="text-xs font-medium text-muted-foreground">{label}</Label>{children}</div>;
}

function ConversationRow({ conversation, href, selected }: { conversation: ConversationSummary; href: string; selected: boolean }) {
  const name = conversation.contact_name || conversation.subject || "New conversation";
  return <Link data-conversation-link to={href} aria-current={selected ? "page" : undefined} className={`block rounded-xl border p-3 transition-colors focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring ${selected ? "border-primary/20 bg-primary/5" : "border-transparent hover:bg-muted/70"}`}>
    <div className="flex items-center gap-2.5">
      <span className="grid size-9 shrink-0 place-items-center rounded-full bg-secondary text-xs font-semibold text-secondary-foreground" aria-hidden="true">{initials(name)}</span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center justify-between gap-2"><p className="truncate text-sm font-semibold">{name}</p>{conversation.last_message_at && <time className="shrink-0 text-[11px] text-muted-foreground" dateTime={conversation.last_message_at}>{relativeTime(conversation.last_message_at)}</time>}</div>
        <p className="mt-0.5 truncate text-xs text-muted-foreground">{conversation.preview || conversation.subject || conversation.contact_address || "No message preview"}</p>
      </div>
      {conversation.unread && <span className="size-2 shrink-0 rounded-full bg-primary" aria-label="Unread" />}
    </div>
    <div className="mt-2.5 flex min-w-0 items-center gap-1.5 pl-[46px]">
      {conversation.priority !== "normal" && <Badge variant={conversation.priority === "urgent" ? "destructive" : "secondary"} className="h-5 px-1.5 text-[10px]">{conversation.priority}</Badge>}
      {conversation.reopened && <Badge variant="outline" className="h-5 px-1.5 text-[10px]">Reopened</Badge>}
      <span className="truncate text-[11px] capitalize text-muted-foreground">{conversation.channel}{conversation.assignee_name ? ` · ${conversation.assignee_name}` : ""}</span>
      {conversation.unread && conversation.unread_count > 1 && <Badge variant="secondary" className="ml-auto h-5 px-1.5 text-[10px]">{conversation.unread_count}</Badge>}
    </div>
  </Link>;
}
