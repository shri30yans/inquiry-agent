import { memberName, type Member } from "@/features/members/api";
import { SelectField, TextField } from "@/shared/ui/Field";
import { LIMITS, type Action } from "./definition";
import styles from "./EditorParts.module.css";

interface ActionFieldsProps {
  action: Action;
  members: Member[];
  onChange: (action: Action) => void;
}

/** The settings each action type needs, with the limits the server enforces. */
export function ActionFields({ action, members, onChange }: ActionFieldsProps) {
  switch (action.type) {
    case "assign_conversation":
      return (
        <div className={styles.fields}>
          <MemberSelect
            label="Assign to"
            emptyLabel="Choose a teammate"
            hint="The conversation is also marked as handled by a person."
            value={action.user_id} members={members} onChange={(user_id) => { onChange({ ...action, user_id }); }} />
        </div>
      );
    case "escalate_conversation":
      return (
        <div className={styles.fields}>
          <TextField
            label="Reason shown to the team"
            hint="The conversation moves to Needs attention and is marked as handled by a person."
            value={action.reason} maxLength={LIMITS.reason} onChange={(event) => { onChange({ ...action, reason: event.target.value }); }} />
          <TextField
            label="Respond within (minutes)"
            type="number"
            inputMode="numeric"
            min={0}
            max={LIMITS.slaMinutes}
            value={action.sla_minutes ? String(action.sla_minutes) : ""}
            hint="Optional. Up to 10080 (7 days)."
            onChange={(event) => { onChange({ ...action, sla_minutes: event.target.value === "" ? 0 : Number(event.target.value) }); }}
          />
          <MemberSelect label="Also assign to" emptyLabel="Keep the current assignee" value={action.user_id ?? ""} members={members} onChange={(user_id) => { onChange({ ...action, user_id }); }} />
        </div>
      );
    case "create_lead":
      return (
        <div className={styles.fields}>
          <TextField
            label="Lead title"
            value={action.title}
            maxLength={LIMITS.leadTitle}
            hint="If the conversation already has an open lead, no second lead is created."
            onChange={(event) => { onChange({ ...action, title: event.target.value }); }}
          />
          <MemberSelect label="Lead owner" emptyLabel="No owner" value={action.user_id ?? ""} members={members} onChange={(user_id) => { onChange({ ...action, user_id }); }} />
        </div>
      );
  }
}

interface MemberSelectProps {
  label: string;
  hint?: string;
  emptyLabel: string;
  value: string;
  members: Member[];
  onChange: (userId: string) => void;
}

function MemberSelect({ label, hint, emptyLabel, value, members, onChange }: MemberSelectProps) {
  const known = value === "" || members.some((member) => member.id === value);
  return (
    <SelectField label={label} hint={hint} value={value} onChange={(event) => { onChange(event.target.value); }}>
      <option value="">{emptyLabel}</option>
      {known ? null : <option value={value}>Former teammate (no longer active)</option>}
      {members.map((member) => (
        <option key={member.id} value={member.id}>
          {memberName(member)}
        </option>
      ))}
    </SelectField>
  );
}
