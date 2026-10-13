import { useState } from "react";
import { Plus, Siren } from "lucide-react";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useEscalationRules, type EscalationRule } from "./api";
import { DeleteRuleDialog } from "./DeleteRuleDialog";
import { EscalationRuleDialog } from "./EscalationRuleDialog";
import { EscalationRuleList } from "./EscalationRuleList";
import { RuleExplainer } from "./RuleExplainer";
import styles from "./EscalationRulesSettings.module.css";

/** Settings section for phrase-based escalation rules. Owners and admins edit; everyone can read. */
export function EscalationRulesSettings() {
  const { role } = useWorkspace();
  const manager = canManage(role);
  const rules = useEscalationRules();
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<EscalationRule | null>(null);
  const openCreate = () => { setCreating(true); };

  return (
    <Panel
      title="Escalation rules"
      description={manager ? "Route urgent messages to a person automatically." : "Only owners and admins can add or delete rules."}
      actions={
        manager ? (
          <Button variant="primary" icon={<Plus size={15} aria-hidden />} onClick={openCreate}>
            New rule
          </Button>
        ) : null
      }
    >
      <RuleExplainer />
      {rules.isPending ? (
        <LoadingState label="Loading rules" />
      ) : rules.isError ? (
        <ErrorState error={rules.error} onRetry={() => void rules.refetch()} />
      ) : rules.data.length === 0 ? (
        <EmptyState
          icon={<Siren size={20} aria-hidden />}
          title="No escalation rules yet"
          description="Add a phrase such as “refund” or “urgent” so those messages reach a person instead of waiting in the inbox."
          action={manager ? <Button onClick={openCreate}>Add your first rule</Button> : undefined}
        />
      ) : (
        <div className={styles.rules}>
          <h3 className={styles.heading}>Rules, in the order they are checked</h3>
          <EscalationRuleList rules={rules.data} onDelete={manager ? setDeleting : undefined} />
        </div>
      )}
      {manager ? (
        <>
          <EscalationRuleDialog open={creating} onClose={() => { setCreating(false); }} />
          <DeleteRuleDialog rule={deleting} onClose={() => { setDeleting(null); }} />
        </>
      ) : null}
    </Panel>
  );
}
