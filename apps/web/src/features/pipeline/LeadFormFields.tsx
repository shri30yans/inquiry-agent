import { memberName, useMembers } from "@/features/members/api";
import { SelectField, TextAreaField, TextField } from "@/shared/ui/Field";
import type { LeadDraft, LeadDraftErrors } from "./leadForm";
import { STAGES, isLeadStage } from "./stages";
import styles from "./forms.module.css";

interface LeadFormFieldsProps {
  draft: LeadDraft;
  errors: LeadDraftErrors;
  /** The current owner's name, shown if they are no longer an active member. */
  ownerName: string;
  onChange: (change: Partial<LeadDraft>) => void;
}

const COMMON_CURRENCIES = ["USD", "EUR", "GBP", "INR", "AUD", "CAD", "SGD", "AED", "JPY"];

/** The opportunity, contact, value and follow-up fields shared by create and edit. */
export function LeadFormFields({ draft, errors, ownerName, onChange }: LeadFormFieldsProps) {
  const members = useMembers();
  const memberList = members.data ?? [];
  const ownerListed = !draft.owner_user_id || memberList.some((member) => member.id === draft.owner_user_id);

  return (
    <>
      <TextField
        label="Opportunity"
        value={draft.title}
        maxLength={200}
        required
        autoFocus
        placeholder="Website redesign quote"
        error={errors.title}
        onChange={(event) => { onChange({ title: event.target.value }); }}
      />
      <div className={styles.row}>
        <TextField label="Contact name" value={draft.contact_name} maxLength={160} onChange={(event) => { onChange({ contact_name: event.target.value }); }} />
        <TextField label="Company" value={draft.company} maxLength={160} onChange={(event) => { onChange({ company: event.target.value }); }} />
      </div>
      <div className={styles.row}>
        <TextField
          label="Contact email"
          type="email"
          value={draft.contact_email}
          maxLength={320}
          error={errors.contact_email}
          onChange={(event) => { onChange({ contact_email: event.target.value }); }}
        />
        <SelectField label="Owner" value={draft.owner_user_id} onChange={(event) => { onChange({ owner_user_id: event.target.value }); }}>
          <option value="">Unassigned</option>
          {ownerListed ? null : <option value={draft.owner_user_id}>{ownerName || "Former member"}</option>}
          {memberList.map((member) => (
            <option key={member.id} value={member.id}>
              {memberName(member)}
            </option>
          ))}
        </SelectField>
      </div>
      <div className={styles.row}>
        <SelectField
          label="Stage"
          value={draft.stage}
          onChange={(event) => {
            const stage = event.target.value;
            if (isLeadStage(stage)) onChange({ stage });
          }}
        >
          {STAGES.map((stage) => (
            <option key={stage.id} value={stage.id}>
              {stage.label}
            </option>
          ))}
        </SelectField>
        <div className={styles.money}>
          <TextField
            label="Estimated value"
            inputMode="decimal"
            value={draft.value}
            placeholder="0.00"
            error={errors.value}
            onChange={(event) => { onChange({ value: event.target.value }); }}
          />
          <TextField
            label="Currency"
            value={draft.currency}
            maxLength={3}
            list="lead-currencies"
            autoCapitalize="characters"
            spellCheck={false}
            error={errors.currency}
            onChange={(event) => { onChange({ currency: event.target.value.toUpperCase() }); }}
          />
          <datalist id="lead-currencies">
            {COMMON_CURRENCIES.map((code) => (
              <option key={code} value={code} />
            ))}
          </datalist>
        </div>
      </div>
      {draft.stage === "lost" ? (
        <TextAreaField
          label="Why was this opportunity lost?"
          value={draft.loss_reason}
          maxLength={500}
          rows={2}
          required
          error={errors.loss_reason}
          onChange={(event) => { onChange({ loss_reason: event.target.value }); }}
        />
      ) : null}
      <div className={styles.row}>
        <TextField
          label="Next step"
          value={draft.next_step}
          maxLength={500}
          placeholder="Send the revised estimate"
          onChange={(event) => { onChange({ next_step: event.target.value }); }}
        />
        <TextField
          label="Follow up"
          type="datetime-local"
          value={draft.follow_up_at}
          hint="A reminder date shown on the lead. No notification is sent."
          onChange={(event) => { onChange({ follow_up_at: event.target.value }); }}
        />
      </div>
    </>
  );
}
