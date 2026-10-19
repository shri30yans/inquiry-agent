import { useId, useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import type { Channel } from "@/shared/api/channelTypes";
import { useCreateWhatsAppTemplate, useUpdateWhatsAppTemplate, type WhatsAppTemplate } from "./api";
import {
  emptyWhatsAppTemplate,
  MAX_BODY_VARIABLES,
  toWhatsAppTemplateInput,
  validateWhatsAppTemplate,
  type WhatsAppTemplateDraft,
  type WhatsAppTemplateErrors,
} from "./whatsAppTemplateForm";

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
      onError: (error: unknown) => { setFailure(errorMessage(error)); },
    };
    if (template) updateTemplate.mutate({ templateId: template.id, template: input }, callbacks);
    else create.mutate(input, callbacks);
  };

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}><DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader><DialogTitle>{template ? `Edit ${template.label}` : "Add WhatsApp template"}</DialogTitle><DialogDescription>Edit the details Inquiry uses to identify this Meta-approved template. This does not change its text or approval in Meta. Only body text variables are supported; media headers and buttons are not.</DialogDescription></DialogHeader>
      <form id={formId} className="grid gap-4" onSubmit={submit} noValidate>
        <div className="grid gap-1.5"><Label htmlFor={`${formId}-account`}>WhatsApp number</Label><Select value={draft.account_id || undefined} onValueChange={(account_id) => { update({ account_id }); }}><SelectTrigger id={`${formId}-account`} aria-invalid={Boolean(errors.account_id)}><SelectValue placeholder="Choose a WhatsApp number" /></SelectTrigger><SelectContent>{accounts.map((account) => <SelectItem key={account.id} value={account.id}>{accountOptionLabel(account)}</SelectItem>)}</SelectContent></Select>{errors.account_id ? <p className="text-xs text-destructive" role="alert">{errors.account_id}</p> : null}</div>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field id={`${formId}-label`} label="Team label" placeholder="Order update" value={draft.label} error={errors.label} hint="What teammates see when choosing a template." onChange={(label) => { update({ label }); }} />
          <Field id={`${formId}-name`} label="Approved template name" placeholder="order_update" value={draft.provider_template_name} error={errors.provider_template_name} hint="Lowercase letters, numbers and underscores." onChange={(provider_template_name) => { update({ provider_template_name }); }} />
          <Field id={`${formId}-locale`} label="Locale" placeholder="en_US" value={draft.language} error={errors.language} hint="The approved language, such as en_US." onChange={(language) => { update({ language }); }} />
          <Field id={`${formId}-count`} label="Body variables" type="number" min={0} max={MAX_BODY_VARIABLES} step={1} value={draft.body_parameter_count} error={errors.body_parameter_count} hint={`How many {{n}} placeholders the body has, 0 to ${MAX_BODY_VARIABLES}.`} onChange={(body_parameter_count) => { update({ body_parameter_count }); }} />
        </div>
      </form>
      {failure ? <p className="text-sm text-destructive" role="alert">{failure}</p> : null}
      <DialogFooter><Button variant="outline" onClick={onClose}>Cancel</Button><Button type="submit" form={formId} disabled={create.isPending || updateTemplate.isPending || accounts.length === 0}>{template ? "Save changes" : "Save template"}</Button></DialogFooter>
    </DialogContent></Dialog>
  );
}

function Field({ id, label, value, onChange, error, hint, placeholder, ...inputProps }: { id: string; label: string; value: string; onChange: (value: string) => void; error?: string; hint?: string; placeholder?: string; type?: string; min?: number; max?: number; step?: number }) {
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} value={value} onChange={(event) => { onChange(event.target.value); }} placeholder={placeholder} aria-invalid={Boolean(error)} {...inputProps} />{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}</div>;
}
