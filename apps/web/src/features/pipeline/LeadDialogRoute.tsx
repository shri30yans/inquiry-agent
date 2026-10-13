import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useLeads, type Lead } from "./api";
import { LeadEditor } from "./LeadEditor";
import { EMPTY_FILTERS, NEW_LEAD } from "./pipelineParams";

interface LeadDialogRouteProps {
  /** The `lead` URL param: "new", a lead id, or "" when no dialog is open. */
  openLead: string;
  /** Leads already loaded for the current filters. */
  leads: Lead[] | undefined;
  onClose: () => void;
}

/** Opens the lead dialog named in the URL, so a lead link survives refresh and can be shared. */
export function LeadDialogRoute({ openLead, leads, onClose }: LeadDialogRouteProps) {
  if (!openLead) return null;
  if (openLead === NEW_LEAD) return <LeadEditor key={NEW_LEAD} lead={null} onClose={onClose} />;
  const lead = leads?.find((item) => item.id === openLead);
  if (lead) return <LeadEditor key={lead.id} lead={lead} onClose={onClose} />;
  return <UnfilteredLeadDialog leadId={openLead} onClose={onClose} />;
}

/**
 * The API has no single-lead endpoint, so a linked lead hidden by the current
 * filters is looked up in the unfiltered list.
 */
function UnfilteredLeadDialog({ leadId, onClose }: { leadId: string; onClose: () => void }) {
  const all = useLeads(EMPTY_FILTERS);
  const lead = all.data?.find((item) => item.id === leadId);
  if (lead) return <LeadEditor key={lead.id} lead={lead} onClose={onClose} />;
  return (
    <Dialog open title="Edit lead" onClose={onClose} footer={<Button onClick={onClose}>Close</Button>}>
      {all.isPending ? <LoadingState label="Loading lead" /> : null}
      {all.isError ? <ErrorState error={all.error} onRetry={() => void all.refetch()} /> : null}
      {all.isSuccess ? <p>This lead no longer exists in this workspace, or the link is incorrect.</p> : null}
    </Dialog>
  );
}
