import { Globe, Mail, MessageCircle, Plug } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { useChannels, type ChannelKind } from "./api";
import { ChannelDialog } from "./ChannelDialog";
import { useChannelDialog } from "./channelDialogParams";
import { ChannelList } from "./ChannelList";
import styles from "./ChannelsSettings.module.css";

export function ChannelsSettings() {
  const { role } = useWorkspace();
  const manage = canManage(role);
  const channels = useChannels();
  const { target, open } = useChannelDialog();
  const connect = (kind: ChannelKind) => {
    open({ mode: "connect", kind });
  };

  return (
    <>
      <Panel
        title="Channels"
        description="Connect email, WhatsApp, or a public website API so customer conversations reach your team."
        actions={manage && channels.data?.length ? <ConnectButtons onConnect={connect} compact /> : null}
      >
        {channels.isPending ? <LoadingState label="Loading channels" /> : null}
        {channels.isError ? <ErrorState error={channels.error} onRetry={() => void channels.refetch()} /> : null}
        {channels.data?.length === 0 ? (
          <EmptyState
            icon={<Plug size={20} aria-hidden />}
            title="No channels connected yet"
            description={
              manage
                ? "Connect email, WhatsApp, or add a public website API for customer messages."
                : "An account admin can connect email, WhatsApp, or a public website API."
            }
            action={manage ? <ConnectButtons onConnect={connect} /> : null}
          />
        ) : null}
        {channels.data?.length ? (
          <ChannelList channels={channels.data} canEdit={manage} onEdit={(id) => { open({ mode: "edit", id }); }} />
        ) : null}
        {!manage && channels.data?.length ? (
          <p className={styles.note}>Only account admins and owners can connect or change channels.</p>
        ) : null}
      </Panel>
      {manage && target && channels.data ? (
        <ChannelDialog
          target={target}
          channels={channels.data}
          onClose={() => { open(null); }}
          onSaved={(id) => { open({ mode: "edit", id }, { replace: true }); }}
        />
      ) : null}
    </>
  );
}

function ConnectButtons({ onConnect, compact = false }: { onConnect: (kind: ChannelKind) => void; compact?: boolean }) {
  const size = compact ? "sm" : "md";
  return (
    <div className={compact ? styles.headerActions : styles.actions}>
      <Button size={size} icon={<Mail size={15} aria-hidden />} onClick={() => { onConnect("email"); }}>
        Connect email
      </Button>
      <Button size={size} icon={<MessageCircle size={15} aria-hidden />} onClick={() => { onConnect("whatsapp"); }}>
        Connect WhatsApp
      </Button>
      <Button size={size} icon={<Globe size={15} aria-hidden />} onClick={() => { onConnect("website"); }}>
        Add website API
      </Button>
    </div>
  );
}
