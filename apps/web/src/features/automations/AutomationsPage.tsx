import { Plus, Workflow } from "lucide-react";
import { useParams } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { ButtonLink } from "@/shared/ui/ButtonLink";
import { Button } from "@/shared/ui/Button";
import { Page } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { NEW_WORKFLOW_ID, useWorkflows, type WorkflowList } from "./api";
import { AutomationDetail } from "./AutomationDetail";
import { AutomationList } from "./AutomationList";
import { NewAutomation } from "./NewAutomation";
import styles from "./AutomationsPage.module.css";

/** Automations: rules that act on new incoming messages. The selected automation lives in the URL. */
export function AutomationsPage() {
  const workflows = useWorkflows();
  const path = useWorkspacePath();
  const canManage = workflows.data?.can_manage ?? false;

  return (
    <Page
      title="Automations"
      description="Rules that check each new incoming email or WhatsApp message and, when it matches, assign the conversation, escalate it or open a pipeline lead. Automations never send messages to customers."
      actions={
        canManage ? (
          <ButtonLink variant="primary" icon={<Plus size={16} aria-hidden />} to={path("automations", NEW_WORKFLOW_ID)}>
            New automation
          </ButtonLink>
        ) : null
      }
    >
      {workflows.isPending ? <LoadingState label="Loading automations" /> : null}
      {workflows.isError ? <ErrorState error={workflows.error} onRetry={() => void workflows.refetch()} /> : null}
      {workflows.data ? <AutomationsLayout list={workflows.data} /> : null}
      {workflows.hasNextPage ? (
        <div className="mt-4 flex justify-center">
          <Button pending={workflows.isFetchingNextPage} onClick={() => void workflows.fetchNextPage()}>Load more automations</Button>
        </div>
      ) : null}
    </Page>
  );
}

function AutomationsLayout({ list }: { list: WorkflowList }) {
  const { workflowId } = useParams();
  const path = useWorkspacePath();
  const creating = workflowId === NEW_WORKFLOW_ID;

  if (list.items.length === 0 && !creating) {
    return (
      <EmptyState
        icon={<Workflow size={20} aria-hidden />}
        title="No automations yet"
        description={
          list.can_manage
            ? "Describe what should happen to incoming messages, for example “send billing questions to Priya”, and get an editable draft to review. Nothing runs until you publish it."
            : "An admin can create rules that assign, escalate or open leads from incoming messages. They will appear here."
        }
        action={
          list.can_manage ? (
            <ButtonLink variant="primary" to={path("automations", NEW_WORKFLOW_ID)}>
              Create your first automation
            </ButtonLink>
          ) : null
        }
      />
    );
  }

  const selected = list.items.find((item) => item.id === workflowId);
  return (
    <div className={list.items.length ? styles.layout : undefined}>
      {list.items.length ? <AutomationList items={list.items} selectedId={workflowId} /> : null}
      <div className={styles.detail}>
        {creating ? <NewAutomation canManage={list.can_manage} /> : null}
        {!creating && selected ? <AutomationDetail workflow={selected} canManage={list.can_manage} /> : null}
        {!creating && !selected ? <NoSelection missing={Boolean(workflowId)} /> : null}
      </div>
    </div>
  );
}

function NoSelection({ missing }: { missing: boolean }) {
  return missing ? (
    <EmptyState title="This automation is not available" description="It may have been archived, or the link is for another workspace. Choose an automation from the list." />
  ) : (
    <EmptyState title="Choose an automation" description="Select an automation from the list to see its rule, test it with a sample message and review its run history." />
  );
}
