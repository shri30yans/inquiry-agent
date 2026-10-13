import { useState } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Page } from "@/shared/ui/Page";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useKnowledge } from "./api";
import { KnowledgeFormDialog, type FormTarget } from "./KnowledgeFormDialog";
import { KnowledgeLibrary } from "./KnowledgeLibrary";

/** The approved facts the reply assistant may cite, with their review and version workflow. */
export function KnowledgePage() {
  const knowledge = useKnowledge();
  const [target, setTarget] = useState<FormTarget | null>(null);
  const canManage = knowledge.data?.can_manage ?? false;

  return (
    <Page
      title="Knowledge"
      description="Verified answers, policies, prices and service details. When the reply assistant drafts a reply, it may cite published facts that have not expired. Drafts and archived facts are never used."
      actions={
        canManage ? (
          <Button variant="primary" icon={<Plus size={16} aria-hidden />} onClick={() => { setTarget({ mode: "create" }); }}>
            Add knowledge
          </Button>
        ) : null
      }
    >
      {knowledge.isPending ? <LoadingState label="Loading knowledge" /> : null}
      {knowledge.isError ? <ErrorState error={knowledge.error} onRetry={() => void knowledge.refetch()} /> : null}
      {knowledge.data ? <KnowledgeLibrary list={knowledge.data} onOpenForm={setTarget} /> : null}
      <KnowledgeFormDialog target={target} onClose={() => { setTarget(null); }} />
    </Page>
  );
}
