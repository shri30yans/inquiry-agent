import { Panel } from "@/shared/ui/Page";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useAssistantSettings } from "./api";
import { AssistantForm } from "./AssistantForm";

export function AssistantSettings() {
  const settings = useAssistantSettings();
  return (
    <Panel
      title="Reply assistant"
      description="Choose whether each channel is off, prepares drafts for review, or automatically sends safe replies. Set separate guidance and handoff messages for email, WhatsApp, and website visitors."
    >
      {settings.isPending ? <LoadingState label="Loading assistant settings" /> : null}
      {settings.isError ? <ErrorState error={settings.error} onRetry={() => void settings.refetch()} /> : null}
      {settings.data ? <AssistantForm settings={settings.data} /> : null}
    </Panel>
  );
}
