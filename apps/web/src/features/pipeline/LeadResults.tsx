import { Link } from "react-router";
import { KanbanSquare, SearchX } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useLeads, type Lead, type LeadFilters, type LeadStage } from "./api";
import { PipelineBoard } from "./PipelineBoard";
import { PipelineList } from "./PipelineList";
import { PipelineSummary } from "./PipelineSummary";
import { NEW_LEAD, hasFilters, type Layout } from "./pipelineParams";

interface LeadResultsProps {
  query: ReturnType<typeof useLeads>;
  filters: LeadFilters;
  layout: Layout;
  editSearch: (lead: string) => string;
  onStageChange: (lead: Lead, stage: LeadStage) => void;
  onOwnerChange: (lead: Lead, ownerId: string) => void;
  onClearFilters: () => void;
}

/** The loaded leads as a board or list, with loading, error and empty states. */
export function LeadResults({ query, filters, layout, editSearch, onStageChange, onOwnerChange, onClearFilters }: LeadResultsProps) {
  if (query.isPending) return <LoadingState label="Loading leads" />;
  if (query.isError) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;

  const leads = query.data ?? [];
  if (leads.length === 0) {
    return hasFilters(filters) ? (
      <EmptyState
        icon={<SearchX size={20} aria-hidden />}
        title="No leads match these filters"
        description="Try a different stage, owner, currency or search, or clear the filters to see every lead."
        action={<Button onClick={onClearFilters}>Clear filters</Button>}
      />
    ) : (
      <EmptyState
        icon={<KanbanSquare size={20} aria-hidden />}
        title="No leads yet"
        description="A lead tracks an opportunity, such as a quote or a deal, through stages from New to Won or Lost. Leads are added by your team; you can link one to the conversation it came from."
        action={<Link to={{ search: editSearch(NEW_LEAD) }}>Create the first lead</Link>}
      />
    );
  }

  return (
    <>
      <PipelineSummary leads={leads} />
      {layout === "list" ? (
        <PipelineList leads={leads} editSearch={editSearch} onStageChange={onStageChange} onOwnerChange={onOwnerChange} />
      ) : (
        <PipelineBoard leads={leads} stageFilter={filters.stage} editSearch={editSearch} onStageChange={onStageChange} />
      )}
      {query.hasNextPage ? (
        <div className="mt-4 flex justify-center">
          <Button pending={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>Load more leads</Button>
        </div>
      ) : null}
    </>
  );
}
