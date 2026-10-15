import { useState, type SyntheticEvent } from "react";
import { Button } from "@/shared/ui/Button";
import { SelectField, TextAreaField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useSaveAssistantSettings, type AssistantReplyMode, type AssistantSettings } from "./api";
import { HANDOFF_MESSAGE_LIMIT, INSTRUCTIONS_LIMIT, instructionsSize, validateHandoffMessage, validateInstructions } from "./assistantRules";
import styles from "./AssistantForm.module.css";

const DEFAULT_HANDOFF_MESSAGE = "I’m checking with our team and will get back to you.";

function modeHint(mode: AssistantReplyMode, channel: string): string {
  switch (mode) {
    case "off":
      return `The assistant will not draft or send ${channel} replies.`;
    case "draft_only":
      return `The assistant prepares ${channel} replies for a teammate to review, edit, and send.`;
    case "safe_auto":
      return `Short answers copied from approved knowledge and one clear clarification question can send automatically. When staff input is needed, the assistant uses the handoff below and escalates the conversation. ${channel.toLowerCase() === "whatsapp" ? "WhatsApp can send free-form replies only within 24 hours of the customer's last message; outside that window, the conversation is escalated without a handoff message. " : ""}Sensitive or unsafe cases stay in review.`;
  }
}

function ModeField({
  channel,
  mode,
  configured,
  manage,
  onChange,
}: {
  channel: string;
  mode: AssistantReplyMode;
  configured: boolean;
  manage: boolean;
  onChange: (mode: AssistantReplyMode) => void;
}) {
  return (
    <SelectField
      label="Reply behavior"
      value={mode}
      disabled={!manage}
      hint={modeHint(mode, channel)}
      onChange={(event) => { onChange(event.target.value as AssistantReplyMode); }}
    >
      <option value="off">Off</option>
      <option value="draft_only" disabled={!configured}>Draft replies for review</option>
      <option value="safe_auto" disabled={!configured}>Send safe replies automatically</option>
    </SelectField>
  );
}

function HandoffField({
  channel,
  value,
  manage,
  error,
  onChange,
}: {
  channel: string;
  value: string;
  manage: boolean;
  error?: string;
  onChange: (value: string) => void;
}) {
  return (
    <TextAreaField
      label={`${channel} handoff message`}
      rows={3}
      value={value}
      readOnly={!manage}
      onChange={(event) => { onChange(event.target.value); }}
      placeholder="I’m checking with our team and will get back to you."
      error={error}
      hint={`${Array.from(value).length} / ${HANDOFF_MESSAGE_LIMIT} characters`}
    />
  );
}

export function AssistantForm({ settings }: { settings: AssistantSettings }) {
  const save = useSaveAssistantSettings();
  const toast = useToast();
  const [emailReplyMode, setEmailReplyMode] = useState(settings.email_reply_mode);
  const [whatsAppReplyMode, setWhatsAppReplyMode] = useState(settings.whatsapp_reply_mode);
  const [websiteReplyMode, setWebsiteReplyMode] = useState(settings.website_reply_mode);
  const [emailHandoffMessage, setEmailHandoffMessage] = useState(settings.email_handoff_message);
  const [whatsAppHandoffMessage, setWhatsAppHandoffMessage] = useState(settings.whatsapp_handoff_message);
  const [websiteHandoffMessage, setWebsiteHandoffMessage] = useState(settings.website_handoff_message);
  const [emailInstructions, setEmailInstructions] = useState(settings.email_instructions);
  const [whatsAppInstructions, setWhatsAppInstructions] = useState(settings.whatsapp_instructions);
  const [websiteInstructions, setWebsiteInstructions] = useState(settings.website_instructions);
  const [failure, setFailure] = useState<string>();
  const manage = Boolean(settings.can_manage);
  const emailInstructionsError = validateInstructions(emailInstructions);
  const whatsAppInstructionsError = validateInstructions(whatsAppInstructions);
  const websiteInstructionsError = validateInstructions(websiteInstructions);
  const emailHandoffError = emailReplyMode === "safe_auto" ? validateHandoffMessage(emailHandoffMessage) : undefined;
  const whatsAppHandoffError = whatsAppReplyMode === "safe_auto" ? validateHandoffMessage(whatsAppHandoffMessage) : undefined;
  const websiteHandoffError = websiteReplyMode === "safe_auto" ? validateHandoffMessage(websiteHandoffMessage) : undefined;
  const dirty = emailReplyMode !== settings.email_reply_mode
    || whatsAppReplyMode !== settings.whatsapp_reply_mode
    || websiteReplyMode !== settings.website_reply_mode
    || emailHandoffMessage.trim() !== settings.email_handoff_message
    || whatsAppHandoffMessage.trim() !== settings.whatsapp_handoff_message
    || websiteHandoffMessage.trim() !== settings.website_handoff_message
    || emailInstructions.trim() !== settings.email_instructions
    || whatsAppInstructions.trim() !== settings.whatsapp_instructions
    || websiteInstructions.trim() !== settings.website_instructions;
  const invalid = Boolean(emailInstructionsError || whatsAppInstructionsError || websiteInstructionsError || emailHandoffError || whatsAppHandoffError || websiteHandoffError);

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (invalid) return;
    setFailure(undefined);
    save.mutate(
      {
        email_reply_mode: emailReplyMode,
        whatsapp_reply_mode: whatsAppReplyMode,
        website_reply_mode: websiteReplyMode,
        email_handoff_message: emailHandoffMessage.trim() || DEFAULT_HANDOFF_MESSAGE,
        whatsapp_handoff_message: whatsAppHandoffMessage.trim() || DEFAULT_HANDOFF_MESSAGE,
        website_handoff_message: websiteHandoffMessage.trim() || DEFAULT_HANDOFF_MESSAGE,
        email_instructions: emailInstructions,
        whatsapp_instructions: whatsAppInstructions,
        website_instructions: websiteInstructions,
      },
      {
        onSuccess: (saved) => {
          setEmailReplyMode(saved.email_reply_mode);
          setWhatsAppReplyMode(saved.whatsapp_reply_mode);
          setWebsiteReplyMode(saved.website_reply_mode);
          setEmailHandoffMessage(saved.email_handoff_message);
          setWhatsAppHandoffMessage(saved.whatsapp_handoff_message);
          setWebsiteHandoffMessage(saved.website_handoff_message);
          setEmailInstructions(saved.email_instructions);
          setWhatsAppInstructions(saved.whatsapp_instructions);
          setWebsiteInstructions(saved.website_instructions);
          toast.success("Assistant settings saved");
        },
        onError: (error) => { setFailure(errorText(error)); },
      },
    );
  };

  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      {!settings.configured ? (
        <p className={styles.status} role="status">Reply generation is unavailable until the server operator configures OPENAI_API_KEY. You can still turn either channel off.</p>
      ) : (
        <p className={styles.status} role="status">Reply behavior applies to new inbound messages after you save.</p>
      )}

      <fieldset className="grid gap-4 rounded-lg border border-border p-4">
        <legend className="px-1 text-sm font-semibold">Email</legend>
        <ModeField channel="email" mode={emailReplyMode} configured={settings.configured} manage={manage} onChange={setEmailReplyMode} />
        {emailReplyMode === "safe_auto" ? (
          <HandoffField channel="Email" value={emailHandoffMessage} manage={manage} error={emailHandoffError} onChange={setEmailHandoffMessage} />
        ) : null}
        <TextAreaField
          label="Email assistant guidance"
          rows={6}
          value={emailInstructions}
          readOnly={!manage}
          onChange={(event) => { setEmailInstructions(event.target.value); }}
          placeholder="Describe the email tone, response style, and relevant business context. Use approved knowledge for facts; do not include secrets."
          error={emailInstructionsError}
          hint={`${instructionsSize(emailInstructions)} / ${INSTRUCTIONS_LIMIT} characters`}
        />
      </fieldset>

      <fieldset className="grid gap-4 rounded-lg border border-border p-4">
        <legend className="px-1 text-sm font-semibold">WhatsApp</legend>
        <ModeField channel="WhatsApp" mode={whatsAppReplyMode} configured={settings.configured} manage={manage} onChange={setWhatsAppReplyMode} />
        {whatsAppReplyMode === "safe_auto" ? (
          <HandoffField channel="WhatsApp" value={whatsAppHandoffMessage} manage={manage} error={whatsAppHandoffError} onChange={setWhatsAppHandoffMessage} />
        ) : null}
        <TextAreaField
          label="WhatsApp assistant guidance"
          rows={6}
          value={whatsAppInstructions}
          readOnly={!manage}
          onChange={(event) => { setWhatsAppInstructions(event.target.value); }}
          placeholder="Describe the WhatsApp tone and response style. Keep messages concise; do not include secrets."
          error={whatsAppInstructionsError}
          hint={`${instructionsSize(whatsAppInstructions)} / ${INSTRUCTIONS_LIMIT} characters`}
        />
      </fieldset>

      <fieldset className="grid gap-4 rounded-lg border border-border p-4">
        <legend className="px-1 text-sm font-semibold">Website API</legend>
        <ModeField channel="website visitors" mode={websiteReplyMode} configured={settings.configured} manage={manage} onChange={setWebsiteReplyMode} />
        {websiteReplyMode === "safe_auto" ? (
          <HandoffField channel="Website" value={websiteHandoffMessage} manage={manage} error={websiteHandoffError} onChange={setWebsiteHandoffMessage} />
        ) : null}
        <TextAreaField
          label="Website assistant guidance"
          rows={6}
          value={websiteInstructions}
          readOnly={!manage}
          onChange={(event) => { setWebsiteInstructions(event.target.value); }}
          placeholder="Describe the website assistant tone and response style. Use approved knowledge for facts; do not include secrets."
          error={websiteInstructionsError}
          hint={`${instructionsSize(websiteInstructions)} / ${INSTRUCTIONS_LIMIT} characters`}
        />
      </fieldset>

      {failure ? <FormError>{failure}</FormError> : null}
      {manage ? (
        <div className={styles.actions}>
          <Button type="submit" variant="primary" pending={save.isPending} disabled={!dirty || invalid}>
            Save settings
          </Button>
        </div>
      ) : (
        <p className={styles.note}>Only account admins and owners can change assistant settings.</p>
      )}
    </form>
  );
}
