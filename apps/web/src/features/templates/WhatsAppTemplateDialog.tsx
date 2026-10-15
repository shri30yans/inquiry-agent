import { useId, useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { SelectField, TextField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { Channel } from "@/features/channels/api";
import { useCreateWhatsAppTemplate, useUpdateWhatsAppTemplate, type WhatsAppTemplate } from "./api";
import {
  emptyWhatsAppTemplate,
  MAX_BODY_VARIABLES,
  toWhatsAppTemplateInput,
  validateWhatsAppTemplate,
  type WhatsAppTemplateDraft,
  type WhatsAppTemplateErrors,
} from "./whatsAppTemplateForm";
import styles from "./TemplateList.module.css";

export function accountOptionLabel(account: Channel): string {
  const name = account.name.trim();
  const base = name && name !== account.address ? `${name} · ${account.address}` : account.address;
  return account.status === "active" ? base : `${base} (not verified)`;
}

interface WhatsAppTemplateDialogProps {
  /** WhatsApp accounts only. */
  accounts: Channel[];
  /** When present, edit the saved Inquiry metadata for this approved template. */
  template?: WhatsAppTemplate;
  onClose: () => void;
}

export function WhatsAppTemplateDialog({ accounts, template, onClose }: WhatsAppTemplateDialogProps) {
  const formId = useId();
  const create = useCreateWhatsAppTemplate();
  const updateTemplate = useUpdateWhatsAppTemplate();
  const toast = useToast();
  const [draft, setDraft] = useState(() => template ? {
    account_id: template.account_id,
    label: template.label,
    provider_template_name: template.provider_template_name,
    language: template.language,
    body_parameter_count: String(template.body_parameter_count),
  } : emptyWhatsAppTemplate(accounts[0]?.id ?? ""));
  const [errors, setErrors] = useState<WhatsAppTemplateErrors>({});
  const [failure, setFailure] = useState<string>();
  const update = (values: Partial<WhatsAppTemplateDraft>) => {
    setDraft((current) => ({ ...current, ...values }));
  };

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const nextErrors = validateWhatsAppTemplate(draft);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;
    setFailure(undefined);
    const input = toWhatsAppTemplateInput(draft);
    const callbacks = {
      onSuccess: () => {
        toast.success(template ? "Template updated" : "Template saved");
        onClose();
      },
      onError: (error: unknown) => { setFailure(errorText(error)); },
    };
    if (template) updateTemplate.mutate({ templateId: template.id, template: input }, callbacks);
    else create.mutate(input, callbacks);
  };

  return (
    <Dialog
      open
      width="lg"
      title={template ? `Edit ${template.label}` : "Add WhatsApp template"}
      description="Edit the details Inquiry uses to identify this Meta-approved template. This does not change its text or approval in Meta. Only body text variables are supported; media headers and buttons are not."
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" pending={create.isPending || updateTemplate.isPending} disabled={accounts.length === 0}>{template ? "Save changes" : "Save template"}</Button>
        </>
      }
    >
      <form id={formId} className={styles.form} onSubmit={submit} noValidate>
        <SelectField label="WhatsApp number" value={draft.account_id} onChange={(event) => { update({ account_id: event.target.value }); }} error={errors.account_id} required>
          {accounts.length === 0 ? <option value="">Connect a WhatsApp number first</option> : null}
          {accounts.map((account) => (
            <option key={account.id} value={account.id}>{accountOptionLabel(account)}</option>
          ))}
        </SelectField>
        <div className={styles.columns}>
          <TextField label="Team label" placeholder="Order update" value={draft.label} onChange={(event) => { update({ label: event.target.value }); }} error={errors.label} hint="What teammates see when choosing a template." required />
          <TextField label="Approved template name" placeholder="order_update" value={draft.provider_template_name} onChange={(event) => { update({ provider_template_name: event.target.value }); }} error={errors.provider_template_name} hint="Lowercase letters, numbers and underscores." autoComplete="off" spellCheck={false} required />
          <TextField label="Locale" placeholder="en_US" value={draft.language} onChange={(event) => { update({ language: event.target.value }); }} error={errors.language} hint="The approved language, such as en_US." autoComplete="off" spellCheck={false} required />
          <TextField label="Body variables" type="number" min={0} max={MAX_BODY_VARIABLES} step={1} value={draft.body_parameter_count} onChange={(event) => { update({ body_parameter_count: event.target.value }); }} error={errors.body_parameter_count} hint={`How many {{n}} placeholders the body has, 0 to ${MAX_BODY_VARIABLES}.`} required />
        </div>
      </form>
      {failure ? <FormError>{failure}</FormError> : null}
    </Dialog>
  );
}
