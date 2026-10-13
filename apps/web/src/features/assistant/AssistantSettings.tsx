import { Panel } from "@/shared/ui/Page";
import { ErrorState, LoadingState } from "@/shared/ui/States";
import { useAssistantSettings } from "./api";
import { AssistantForm } from "./AssistantForm";

export function AssistantSettings() {
  const settings = useAssistantSettings();
  return (
    <Panel
      title="Reply assistant"
      description="The assistant drafts replies to new inbound messages from the conversation and your guidance. It never sends anything: a teammate reviews, edits and sends every reply."
    >
      {settings.isPending ? <LoadingState label="Loading assistant settings" /> : null}
      {settings.isError ? <ErrorState error={settings.error} onRetry={() => void settings.refetch()} /> : null}
      {settings.data ? <AssistantForm settings={settings.data} /> : null}
    </Panel>
  );
}
