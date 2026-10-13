import { useCallback } from "react";
import { memberName, useMembers } from "@/features/members/api";
import { Button } from "@/shared/ui/Button";
import { SelectField, TextField } from "@/shared/ui/Field";
import { useDraftText } from "@/shared/lib/useDraftText";
import type { LeadFilters } from "./api";
import { hasFilters } from "./pipelineParams";
import { STAGES, isLeadStage } from "./stages";
import styles from "./PipelineFilters.module.css";

interface PipelineFiltersProps {
  filters: LeadFilters;
  onChange: (change: Partial<LeadFilters>) => void;
}

const upper = (text: string) => text.trim().toUpperCase();
const isCurrencyFilter = (value: string) => value === "" || /^[A-Z]{3}$/.test(value);

export function PipelineFilters({ filters, onChange }: PipelineFiltersProps) {
  const members = useMembers();
  const commitQuery = useCallback((query: string) => { onChange({ query }); }, [onChange]);
  const commitCurrency = useCallback((currency: string) => { onChange({ currency }); }, [onChange]);
  const [query, setQuery] = useDraftText(filters.query, commitQuery);
  const [currency, setCurrency] = useDraftText(filters.currency, commitCurrency, { normalize: upper, accept: isCurrencyFilter });

  return (
    <div className={styles.filters} role="search" aria-label="Filter leads">
      <div className={styles.search}>
        <TextField
          label="Search"
          type="search"
          value={query}
          maxLength={160}
          placeholder="Title, contact, email or company"
          onChange={(event) => {
            setQuery(event.target.value);
          }}
        />
      </div>
      <SelectField
        label="Stage"
        value={filters.stage}
        onChange={(event) => {
          const stage = event.target.value;
          onChange({ stage: isLeadStage(stage) ? stage : "" });
        }}
      >
        <option value="">Any stage</option>
        {STAGES.map((stage) => (
          <option key={stage.id} value={stage.id}>
            {stage.label}
          </option>
        ))}
      </SelectField>
      <SelectField
        label="Owner"
        value={filters.owner}
        onChange={(event) => {
          onChange({ owner: event.target.value });
        }}
      >
        <option value="">Anyone</option>
        <option value="unassigned">Unassigned</option>
        {(members.data ?? []).map((member) => (
          <option key={member.id} value={member.id}>
            {memberName(member)}
          </option>
        ))}
      </SelectField>
      <div className={styles.currency}>
        <TextField
          label="Currency"
          value={currency}
          maxLength={3}
          placeholder="Any"
          autoCapitalize="characters"
          spellCheck={false}
          error={/^[a-z]*$/i.test(currency.trim()) ? undefined : "Use letters only, such as USD"}
          onChange={(event) => {
            setCurrency(event.target.value);
          }}
        />
      </div>
      {hasFilters(filters) ? (
        <Button
          variant="ghost"
          size="sm"
          className={styles.clear}
          onClick={() => {
            onChange({ stage: "", owner: "", currency: "", query: "" });
          }}
        >
          Clear filters
        </Button>
      ) : null}
    </div>
  );
}
