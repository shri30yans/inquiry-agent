import { EmailRepliesSettings } from "./EmailRepliesSettings";
import { WhatsAppTemplatesSettings } from "./WhatsAppTemplatesSettings";

export function SavedRepliesSettings() {
  return (
    <div className="grid gap-6">
      <p className="max-w-[72ch] text-sm text-muted-foreground">
        Reuse common answers across your team. Email replies are editable snippets. WhatsApp entries must already be approved by Meta; changes here update only Inquiry and are never submitted to Meta.
      </p>
      <EmailRepliesSettings />
      <WhatsAppTemplatesSettings />
    </div>
  );
}
