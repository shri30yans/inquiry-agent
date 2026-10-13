import { memberName, useMembers } from "@/features/members/api";
import type { Lead, LeadStage } from "./api";
import { InlineSelect } from "./InlineSelect";
import { STAGES, isLeadStage } from "./stages";

interface StageSelectProps {
  lead: Lead;
  disabled?: boolean;
  onChange: (lead: Lead, stage: LeadStage) => void;
}

/** Moves a lead to another stage without opening the full form. */
export function StageSelect({ lead, disabled, onChange }: StageSelectProps) {
  return (
    <InlineSelect
      label={`Stage for ${lead.title}`}
      value={lead.stage}
      disabled={disabled}
      onChange={(event) => {
        const stage = event.target.value;
        if (isLeadStage(stage)) onChange(lead, stage);
      }}
    >
      {STAGES.map((stage) => (
        <option key={stage.id} value={stage.id}>
          {stage.label}
        </option>
      ))}
    </InlineSelect>
  );
}

interface OwnerSelectProps {
  lead: Lead;
  disabled?: boolean;
  onChange: (lead: Lead, ownerId: string) => void;
}

/** Assigns a lead to a teammate, or unassigns it. */
export function OwnerSelect({ lead, disabled, onChange }: OwnerSelectProps) {
  const members = useMembers();
  const ownerId = lead.owner_user_id ?? "";
  const ownerListed = !ownerId || (members.data ?? []).some((member) => member.id === ownerId);
  return (
    <InlineSelect
      label={`Owner of ${lead.title}`}
      value={ownerId}
      disabled={disabled}
      onChange={(event) => {
        onChange(lead, event.target.value);
      }}
    >
      <option value="">Unassigned</option>
      {ownerListed ? null : <option value={ownerId}>{lead.owner_name || "Former member"}</option>}
      {(members.data ?? []).map((member) => (
        <option key={member.id} value={member.id}>
          {memberName(member)}
        </option>
      ))}
    </InlineSelect>
  );
}
