import { SlidersHorizontal } from "lucide-react";
import { memberName, useMembers } from "@/features/members/api";
import { Button } from "@/shared/ui/Button";
import { CheckboxField, SelectField, TextField } from "@/shared/ui/Field";
import { useDraftText } from "@/shared/lib/useDraftText";
import { channelLabels } from "../labels";
import { emptyFilters, panelFilterCount, parseChannel, TAG_MAX_LENGTH, type InboxFilters } from "../filters";
import styles from "./FilterPanel.module.css";

interface FilterPanelProps {
  filters: InboxFilters;
  onChange: (next: InboxFilters, options?: { replace?: boolean }) => void;
}

/** Channel, assignee, customer tag and unread refinements, collapsed until needed. */
export function FilterPanel({ filters, onChange }: FilterPanelProps) {
  const members = useMembers();
  const count = panelFilterCount(filters);
  const [tag, setTag] = useDraftText(filters.tag, (next) => {
    onChange({ ...filters, tag: next }, { replace: true });
  });
  const knownAssignee = !filters.assignee || filters.assignee === "unassigned" || members.data?.some((member) => member.id === filters.assignee);

  return (
    <details className={styles.panel} open={count > 0 || undefined}>
      <summary className={styles.summary}>
        <SlidersHorizontal size={15} aria-hidden />
        Filters
        {count ? <span className={styles.count}>{count} on</span> : null}
      </summary>
      <div className={styles.fields}>
        <SelectField
          label="Channel"
          value={filters.channel}
          onChange={(event) => {
            onChange({ ...filters, channel: parseChannel(event.target.value) });
          }}
        >
          <option value="">Any channel</option>
          <option value="email">{channelLabels.email}</option>
          <option value="whatsapp">{channelLabels.whatsapp}</option>
          <option value="website">{channelLabels.website}</option>
        </SelectField>
        <SelectField
          label="Assigned to"
          value={filters.assignee}
          hint={members.isError ? "Teammates could not be loaded." : undefined}
          onChange={(event) => {
            onChange({ ...filters, assignee: event.target.value });
          }}
        >
          <option value="">Anyone</option>
          <option value="unassigned">Unassigned</option>
          {members.data?.map((member) => (
            <option key={member.id} value={member.id}>
              {memberName(member)}
            </option>
          ))}
          {knownAssignee ? null : <option value={filters.assignee}>Former teammate</option>}
        </SelectField>
        <TextField
          label="Customer tag"
          value={tag}
          maxLength={TAG_MAX_LENGTH}
          placeholder="e.g. vip"
          autoComplete="off"
          onChange={(event) => {
            setTag(event.target.value);
          }}
        />
        <CheckboxField
          label="Unread only"
          checked={filters.unread}
          onChange={(event) => {
            onChange({ ...filters, unread: event.target.checked });
          }}
        />
        {count ? (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              onChange({ ...emptyFilters, status: filters.status, query: filters.query });
            }}
          >
            Clear filters
          </Button>
        ) : null}
      </div>
    </details>
  );
}
