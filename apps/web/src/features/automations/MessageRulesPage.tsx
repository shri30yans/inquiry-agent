import { Plus } from "lucide-react";
import { Link, useParams } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { NEW_WORKFLOW_ID, useWorkflows, useWorkflow } from "./api";
import { AutomationDetail } from "./AutomationDetail";
import { AutomationList } from "./AutomationList";
import { NewAutomation } from "./NewAutomation";

/** List → rule editor. Rules perform deterministic routing actions before responses. */
export function MessageRulesPage() {
  const workflows = useWorkflows();
  const { workflowId } = useParams();
  const path = useAccountPath();
  const detail = useWorkflow(workflowId);
  const canManage =
    detail.data?.can_manage ?? workflows.data?.can_manage ?? false;
  const selected = detail.data?.item;
  const creating = workflowId === NEW_WORKFLOW_ID;
  return (
    <div className="grid gap-6 p-4 sm:p-6">
      <PageHeader title={
        workflowId
          ? creating
            ? "New message rule"
            : (selected?.name ?? "Message rule")
          : "Message rules"
      } description={
        workflowId
          ? "Choose what the message must say, then the actions to take. Test your rule before publishing."
          : "If a customer says this, do that. Match message text to assign a teammate, escalate a conversation, or create a lead. Rules do not send customer replies."
      } actions={
        workflowId ? (
          <Button asChild variant="outline"><Link to={path("assistant", "rules")}>
            ← All message rules
          </Link></Button>
        ) : canManage ? (
          <Button asChild><Link to={path("assistant", "rules", NEW_WORKFLOW_ID)}>
            <Plus size={16} aria-hidden />
            New message rule
          </Link></Button>
        ) : null
      } />
      {(workflowId && !creating ? detail.isPending : workflows.isPending) ? (
        <LoadingState label="Loading message rules" />
      ) : null}
      {(workflowId && !creating ? detail.isError : workflows.isError) ? (
        <ErrorState
          error={detail.error ?? workflows.error}
          onRetry={() => {
            void (workflowId && !creating
              ? detail.refetch()
              : workflows.refetch());
          }}
        />
      ) : null}
      {(workflowId && !creating ? detail.data : workflows.data) ? (
        <>
          {creating ? (
            <NewAutomation canManage={canManage} />
          ) : selected ? (
            <AutomationDetail workflow={selected} canManage={canManage} />
          ) : workflowId ? (
            <EmptyState
              title="Rule not found"
              description="Choose another rule, or load more rules to find it."
            />
          ) : workflows.data?.items.length ? (
          <Card><CardContent>
              <AutomationList
                items={workflows.data.items}
                selectedId={undefined}
              />
          </CardContent></Card>
          ) : (
            <EmptyState
              title="No message rules yet"
              description="For example: if a message contains “billing”, assign it to your billing teammate. Start with a recipe or describe your rule in plain language."
              action={
                canManage ? (
                  <Button asChild><Link to={path("assistant", "rules", NEW_WORKFLOW_ID)}>
                    Create your first rule
                  </Link></Button>
                ) : undefined
              }
            />
          )}
        </>
      ) : null}
      {!workflowId && workflows.hasNextPage ? (
        <div>
          <Button
          disabled={workflows.isFetchingNextPage}
          onClick={() => { void workflows.fetchNextPage(); }}
          >
            Load more rules
          </Button>
        </div>
      ) : null}
    </div>
  );
}
