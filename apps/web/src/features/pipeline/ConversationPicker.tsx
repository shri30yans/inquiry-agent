import { useState } from "react";
import { SelectField, TextField } from "@/shared/ui/Field";
import { useDebouncedValue } from "@/shared/lib/useDebouncedValue";
import { useConversationOptions, type ConversationOption } from "./api";
import styles from "./forms.module.css";

interface ConversationPickerProps {
  value: string;
  onChange: (conversationId: string) => void;
}

/** Links a new lead to the conversation it came from, searched by customer or subject. */
export function ConversationPicker({ value, onChange }: ConversationPickerProps) {
  const [search, setSearch] = useState("");
  const query = useDebouncedValue(search.trim());
  const options = useConversationOptions(query);
  const items = options.data ?? [];
  const selectedMissing = value !== "" && !items.some((item) => item.id === value);

  return (
    <fieldset className={styles.fieldset}>
      <legend className={styles.legend}>Related conversation</legend>
      <div className={styles.row}>
        <TextField
          label="Find a conversation"
          type="search"
          value={search}
          maxLength={160}
          placeholder="Customer, address or subject"
          onChange={(event) => {
            setSearch(event.target.value);
          }}
        />
        <SelectField
          label="Conversation"
          value={value}
          error={options.isError ? "Conversations could not be loaded." : undefined}
          hint={options.isFetching ? "Searching…" : "The lead stage stays separate from the conversation status."}
          onChange={(event) => {
            onChange(event.target.value);
          }}
        >
          <option value="">No linked conversation</option>
          {selectedMissing ? <option value={value}>Selected conversation</option> : null}
          {items.map((item) => (
            <option key={item.id} value={item.id}>
              {optionLabel(item)}
            </option>
          ))}
        </SelectField>
      </div>
    </fieldset>
  );
}

export function optionLabel(item: ConversationOption): string {
  const who = item.contact_name || item.contact_address || "Customer";
  const what = item.subject || item.preview || "Conversation";
  const label = `${who} · ${what}`;
  return label.length > 100 ? `${label.slice(0, 99)}…` : label;
}
