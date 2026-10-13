import { Plus } from "lucide-react";
import { SavedViewsBar } from "@/features/saved-views/SavedViewsBar";
import { ButtonLink } from "@/shared/ui/ButtonLink";
import { Page } from "@/shared/ui/Page";
import { useLeads } from "./api";
import { LeadDialogRoute } from "./LeadDialogRoute";
import { LeadResults } from "./LeadResults";
import { LayoutToggle } from "./LayoutToggle";
import { LossReasonDialog } from "./LossReasonDialog";
import { PipelineFilters } from "./PipelineFilters";
import { NEW_LEAD, filtersToView } from "./pipelineParams";
import { useLeadChanges } from "./useLeadChanges";
import { usePipelineParams } from "./usePipelineParams";
import styles from "./PipelinePage.module.css";

export function PipelinePage() {
  const params = usePipelineParams();
  const leads = useLeads(params.filters);
  const changes = useLeadChanges();

  return (
    <Page
      title="Pipeline"
      description="Track opportunities by stage, separately from the status of the conversations they came from."
      actions={
        <ButtonLink variant="primary" icon={<Plus size={16} aria-hidden />} to={{ search: params.leadSearch(NEW_LEAD) }}>
          New lead
        </ButtonLink>
      }
    >
      <div className={styles.toolbar}>
        <SavedViewsBar
          scope="pipeline"
          filters={filtersToView(params.filters)}
          isActive={(view) => view.id === params.viewId}
          summary="the current stage, owner, currency and search filters"
          onApply={params.applyView}
          onSaved={params.markViewSaved}
          onDeleted={() => {
            params.applyView(null);
          }}
        />
        <LayoutToggle layout={params.layout} onChange={params.setLayout} />
      </div>
      <PipelineFilters filters={params.filters} onChange={params.setFilters} />
      <LeadResults
        query={leads}
        filters={params.filters}
        layout={params.layout}
        editSearch={params.leadSearch}
        onStageChange={changes.changeStage}
        onOwnerChange={changes.changeOwner}
        onClearFilters={() => {
          params.applyView(null);
        }}
      />
      <LeadDialogRoute
        openLead={params.openLead}
        leads={leads.data}
        onClose={() => {
          params.setOpenLead("");
        }}
      />
      {changes.lossPending ? (
        <LossReasonDialog key={changes.lossPending.id} lead={changes.lossPending} onConfirm={changes.confirmLoss} onCancel={changes.cancelLoss} />
      ) : null}
    </Page>
  );
}
