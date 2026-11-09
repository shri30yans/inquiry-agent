import { ChannelNavigation } from "./ChannelNavigation";
import { useState, type ReactNode, type SyntheticEvent } from "react";
import { ArrowLeft, Save } from "lucide-react";
import { Link, useParams } from "react-router";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Card } from "@/shared/ui/card";
import { PageHeader } from "@/shared/ui/page-header";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { errorMessage } from "./errorMessage";
import { toast } from "sonner";
import { useChannels, useSaveWebsiteChannel } from "./api";
import type { Channel } from "@/shared/api/channelTypes";
import { WebsiteWidgetEditor } from "./WebsiteWidgetEditor";
import { toWebsiteInput, validateWebsiteDraft, websiteDraftFrom, type WebsiteFieldErrors } from "./websiteForm";

export function WebsiteWidgetSettingsPage() {
  const { channelId = "" } = useParams();
  const path = useAccountPath();
  const { role } = useWorkspace();
  const channels = useChannels();
  const channel = channels.data?.find((item) => item.id === channelId);
  const back = <Button asChild><Link to={path("channels")}><ArrowLeft size={15} aria-hidden />Back to channels</Link></Button>;

  if (channels.isPending) return <main className="grid gap-6 p-6"><PageHeader title="Widget editor" description="Customize how the website chat looks and feels." /><LoadingState label="Loading website channel" /></main>;
  if (channels.isError) return <main className="grid gap-6 p-6"><PageHeader title="Widget editor" description="Customize how the website chat looks and feels." /><ErrorState error={channels.error} onRetry={() => void channels.refetch()} /></main>;
  if (!channel || channel.channel !== "website") {
    return <main className="grid gap-6 p-6"><PageHeader title="Widget editor" description="Customize how the website chat looks and feels." /><EmptyState title="Website channel not found" description="This channel may have been removed or the link may be out of date." action={back} /></main>;
  }
  if (!canManage(role)) {
    return <main className="grid gap-6 p-6"><PageHeader title="Widget editor" description={`Customize ${channel.name}'s website chat.`} actions={back} /><EmptyState title="You can’t edit this widget" description="An account admin or owner can change website chat appearance." /></main>;
  }

  return <LoadedWidgetEditor channel={channel} back={back} />;
}

function LoadedWidgetEditor({ channel, back }: { channel: Channel; back: ReactNode }) {
  const [draft, setDraft] = useState(() => websiteDraftFrom(channel));
  const [errors, setErrors] = useState<WebsiteFieldErrors>({});
  const [failure, setFailure] = useState<string>();
  const save = useSaveWebsiteChannel(() => { toast.success("Widget appearance saved"); });

  function submit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextErrors = validateWebsiteDraft(draft);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setFailure(undefined);
    save.mutate({ accountId: channel.id, input: toWebsiteInput(draft) }, {
      onError: (error) => { setFailure(errorMessage(error)); },
    });
  }

  const update = (values: Partial<typeof draft.widget>) => {
    setDraft((current) => ({ ...current, widget: { ...current.widget, ...values } }));
  };

  return (
    <main className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title="Widget editor" description={`Customize the website chat for ${channel.name}. Preview changes as you make them, then save to publish.`} actions={<>{back}<Button type="submit" form="website-widget-settings" disabled={save.isPending} aria-busy={save.isPending}><Save size={15} aria-hidden />Save changes</Button></>} />
      <ChannelNavigation channel={channel} />
      <Card>
        <form id="website-widget-settings" onSubmit={submit} noValidate className="grid gap-6 p-5 max-sm:p-4">
          <WebsiteWidgetEditor value={draft.widget} errors={errors} onChange={update} />
          {failure ? <p role="alert" className="m-0 rounded-md border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">{failure}</p> : null}
          <div className="flex items-center justify-between gap-4 border-t border-border pt-4 max-sm:flex-col max-sm:items-stretch">
            <p className="m-0 max-w-[65ch] text-xs leading-relaxed text-muted-foreground">Appearance is served from your saved channel settings. The installed chat loads the latest settings when its widget script loads.</p>
            <Button type="submit" disabled={save.isPending} aria-busy={save.isPending}>Save widget appearance</Button>
          </div>
        </form>
      </Card>
    </main>
  );
}
