import { useId, useState, type SubmitEvent } from "react";
import { memberName, useMembers } from "@/features/members/api";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { SelectField, TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useCreateEscalationRule } from "./api";
import { emptyRuleDraft, RULE_LIMITS, slaSummary, validateRule, type RuleDraft, type RuleErrors } from "./ruleForm";
import styles from "./EscalationRuleDialog.module.css";

interface EscalationRuleDialogProps {
  open: boolean;
  onClose: () => void;
}

/** Creates a phrase rule. The draft resets each time the dialog closes. */
export function EscalationRuleDialog({ open, onClose }: EscalationRuleDialogProps) {
  const formId = useId();
  const create = useCreateEscalationRule();
  const toast = useToast();
  const [draft, setDraft] = useState<RuleDraft>(emptyRuleDraft);
  const [errors, setErrors] = useState<RuleErrors>({});

  function update(field: keyof RuleDraft, value: string) {
    setDraft((current) => ({ ...current, [field]: value }));
  }

  function close() {
    setDraft(emptyRuleDraft);
    setErrors({});
    create.reset();
    onClose();
  }

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const result = validateRule(draft);
    if (!result.ok) {
      setErrors(result.errors);
      return;
    }
    setErrors({});
    create.mutate(result.rule, {
      onSuccess: () => {
        toast.success(`Added rule “${result.rule.name}”`);
        close();
      },
    });
  }

  return (
    <Dialog
      open={open}
      onClose={close}
      title="New escalation rule"
      description="When an inbound message contains the phrase, its conversation moves to Needs attention."
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" pending={create.isPending}>
            Add rule
          </Button>
        </>
      }
    >
      <form id={formId} className={styles.form} onSubmit={submit} noValidate>
        <TextField
          label="Rule name"
          value={draft.name}
          maxLength={RULE_LIMITS.name}
          placeholder="Urgent requests"
          error={errors.name}
          onChange={(event) => { update("name", event.target.value); }}
        />
        <TextField
          label="Message contains"
          value={draft.matchText}
          maxLength={RULE_LIMITS.matchText}
          placeholder="urgent"
          hint="Case-insensitive. Matches anywhere in an email's subject or body, or in a WhatsApp message."
          error={errors.matchText}
          onChange={(event) => { update("matchText", event.target.value); }}
        />
        <AssigneeSelect value={draft.assigneeUserId} onChange={(value) => { update("assigneeUserId", value); }} />
        <div className={styles.pair}>
          <TextField
            label="Priority"
            type="number"
            inputMode="numeric"
            min={0}
            max={RULE_LIMITS.priorityMax}
            value={draft.priority}
            hint="0 to 1000. When several rules match, the highest priority wins."
            error={errors.priority}
            onChange={(event) => { update("priority", event.target.value); }}
          />
          <TextField
            label="SLA in minutes"
            type="number"
            inputMode="numeric"
            min={0}
            max={RULE_LIMITS.slaMinutesMax}
            value={draft.slaMinutes}
            hint={slaHint(draft.slaMinutes)}
            error={errors.slaMinutes}
            onChange={(event) => { update("slaMinutes", event.target.value); }}
          />
        </div>
        {create.isError ? (
          <p className={styles.error} role="alert">
            {errorText(create.error)}
          </p>
        ) : null}
      </form>
    </Dialog>
  );
}

function slaHint(raw: string): string {
  const minutes = Number(raw);
  if (!Number.isInteger(minutes) || minutes <= 0) return "0 means no SLA. Up to 10080 (7 days).";
  return `${slaSummary(minutes)}. If still unresolved by then, the owner gets an in-app notification.`;
}

function AssigneeSelect({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const members = useMembers();
  return (
    <SelectField
      label="Assign to"
      value={value}
      disabled={members.isPending}
      hint={members.isError ? `Teammates could not be loaded: ${errorText(members.error)}` : "Leave as is to keep whoever already owns the conversation."}
      onChange={(event) => { onChange(event.target.value); }}
    >
      <option value="">Keep current assignee</option>
      {members.data?.map((member) => (
        <option key={member.id} value={member.id}>
          {memberName(member)}
        </option>
      ))}
    </SelectField>
  );
}
