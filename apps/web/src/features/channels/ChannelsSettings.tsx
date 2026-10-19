import { Link } from "react-router";
import { Globe, Mail, MessageCircle, Plug, Sparkles } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { PageHeader } from "@/shared/ui/page-header";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { useChannels } from "./api";
import type { ChannelKind } from "@/shared/api/channelTypes";
import { ChannelDialog } from "./ChannelDialog";
import { useChannelDialog } from "./channelDialogParams";
import { ChannelList } from "./ChannelList";

export function ChannelsSettings() {
  const { role } = useWorkspace();
  const manage = canManage(role);
  const channels = useChannels();
  const { target, open } = useChannelDialog();
  const connect = (kind: ChannelKind) => {
    open({ mode: "connect", kind });
  };

  return (
    <main className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title="Channels" description="Add a website chat widget first, then connect email or WhatsApp so customer conversations reach your team." actions={manage && channels.data?.length ? <ConnectButtons onConnect={connect} compact /> : null} />
      <Card>
        <CardContent className="p-0">
        {channels.isPending ? <LoadingState label="Loading channels" /> : null}
        {channels.isError ? <ErrorState error={channels.error} onRetry={() => void channels.refetch()} /> : null}
        {channels.data?.length === 0 ? (
          <EmptyState
            icon={<Plug size={20} aria-hidden />}
            title="No channels connected yet"
            description={
              manage
                ? "Add a website chat widget, connect email, or connect WhatsApp to bring customer messages into Inquiry."
                : "An account admin can add a website chat widget or connect email and WhatsApp."
            }
            action={manage ? <ConnectButtons onConnect={connect} /> : null}
          />
        ) : null}
        {channels.data?.length ? (
          <ChannelList channels={channels.data} canEdit={manage} onEdit={(id) => { open({ mode: "edit", id }); }} />
        ) : null}
        {!manage && channels.data?.length ? (
          <p className="border-t border-border px-5 py-3 text-sm text-muted-foreground max-sm:px-4">Only account admins and owners can connect or change channels.</p>
        ) : null}
        </CardContent>
      </Card>
      {manage && target && channels.data ? (
        <ChannelDialog
          target={target}
          channels={channels.data}
          onClose={() => { open(null); }}
          onSaved={(id) => { open({ mode: "edit", id }, { replace: true }); }}
        />
      ) : null}
    </main>
  );
}

function ConnectButtons({ onConnect, compact = false }: { onConnect: (kind: ChannelKind) => void; compact?: boolean }) {
  return (
    <div className={compact ? "flex shrink-0 flex-wrap gap-2" : "flex flex-wrap justify-center gap-2"}>
      <Button asChild size={compact ? "sm" : "default"}>
        <Link to="/app/setup/email"><Sparkles size={15} aria-hidden />Reply to email automatically</Link>
      </Button>
      <Button size={compact ? "sm" : "default"} onClick={() => { onConnect("website"); }}>
        <Globe size={15} aria-hidden />
        Add website widget
      </Button>
      <Button size={compact ? "sm" : "default"} onClick={() => { onConnect("email"); }}>
        <Mail size={15} aria-hidden />
        Connect email
      </Button>
      <Button size={compact ? "sm" : "default"} onClick={() => { onConnect("whatsapp"); }}>
        <MessageCircle size={15} aria-hidden />
        Connect WhatsApp
      </Button>
    </div>
  );
}
