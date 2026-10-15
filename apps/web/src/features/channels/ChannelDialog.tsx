import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import type { Channel } from "./api";
import type { ChannelDialogTarget } from "./channelDialogParams";
import { EmailChannelDialog } from "./EmailChannelDialog";
import { WebsiteChannelDialog } from "./WebsiteChannelDialog";
import { WhatsAppChannelDialog } from "./WhatsAppChannelDialog";

interface ChannelDialogProps {
  target: NonNullable<ChannelDialogTarget>;
  channels: Channel[];
  onClose: () => void;
  /** Called once a new account exists, so the URL can point at it. */
  onSaved: (id: string) => void;
}

/**
 * Opens the dialog for the URL's target. Connecting and editing render the
 * same component in the same place, so switching the URL to the new account
 * after it is created keeps the form as typed.
 */
export function ChannelDialog({ target, channels, onClose, onSaved }: ChannelDialogProps) {
  const channel = target.mode === "edit" ? channels.find((item) => item.id === target.id) : undefined;
  const kind = target.mode === "edit" ? channel?.channel : target.kind;
  if (kind === "email") return <EmailChannelDialog channel={channel} onClose={onClose} onSaved={onSaved} />;
  if (kind === "whatsapp") return <WhatsAppChannelDialog channel={channel} onClose={onClose} onSaved={onSaved} />;
  if (kind === "website") return <WebsiteChannelDialog channel={channel} onClose={onClose} onSaved={onSaved} />;
  return (
    <Dialog open title="Channel not found" onClose={onClose} footer={<Button onClick={onClose}>Close</Button>}>
      <p>This channel is not connected to this account. It may have been removed, or the link is out of date.</p>
    </Dialog>
  );
}
