import { SelectField, TextAreaField, TextField } from "@/shared/ui/Field";
import { KNOWLEDGE_KINDS, type KnowledgeKind } from "./api";
import { kindLabels } from "./describe";
import { KNOWLEDGE_LIMITS, type KnowledgeFormErrors, type KnowledgeFormValues } from "./knowledgeForm";
import styles from "./KnowledgeFormFields.module.css";

interface KnowledgeFormFieldsProps {
  values: KnowledgeFormValues;
  errors: KnowledgeFormErrors;
  onChange: (values: KnowledgeFormValues) => void;
}

export function KnowledgeFormFields({ values, errors, onChange }: KnowledgeFormFieldsProps) {
  const set = <K extends keyof KnowledgeFormValues>(key: K, value: KnowledgeFormValues[K]) => { onChange({ ...values, [key]: value }); };
  return (
    <>
      <TextField label="Title" value={values.title} maxLength={KNOWLEDGE_LIMITS.title} placeholder="Standard delivery time" error={errors.title} onChange={(event) => { set("title", event.target.value); }} />
      <div className={styles.pair}>
        <SelectField label="Type" value={values.kind} onChange={(event) => { set("kind", event.target.value as KnowledgeKind); }}>
          {KNOWLEDGE_KINDS.map((kind) => (
            <option key={kind} value={kind}>
              {kindLabels[kind]}
            </option>
          ))}
        </SelectField>
        <TextField label="Tags" value={values.tags} placeholder="shipping, delivery" hint="Separate tags with commas." error={errors.tags} onChange={(event) => { set("tags", event.target.value); }} />
      </div>
      <TextAreaField
        label="Approved answer or fact"
        rows={7}
        value={values.body}
        maxLength={KNOWLEDGE_LIMITS.body}
        placeholder="Write the exact fact your team has verified."
        error={errors.body}
        onChange={(event) => { set("body", event.target.value); }}
      />
      <div className={styles.pair}>
        <TextField label="Source name" value={values.source_label} maxLength={KNOWLEDGE_LIMITS.sourceLabel} placeholder="Delivery policy" error={errors.source_label} onChange={(event) => { set("source_label", event.target.value); }} />
        <TextField label="Source link" type="url" value={values.source_url} maxLength={KNOWLEDGE_LIMITS.sourceUrl} placeholder="https://example.com/policy" error={errors.source_url} onChange={(event) => { set("source_url", event.target.value); }} />
      </div>
      <TextField
        label="Expires (optional)"
        type="datetime-local"
        value={values.expires_at}
        hint="After this time the assistant stops citing the fact, and an expired draft cannot be published."
        error={errors.expires_at}
        onChange={(event) => { set("expires_at", event.target.value); }}
      />
    </>
  );
}
