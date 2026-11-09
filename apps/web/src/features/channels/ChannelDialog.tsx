import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import type { Channel } from "@/shared/api/channelTypes";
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
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent><DialogHeader><DialogTitle>Channel not found</DialogTitle></DialogHeader>
      <p className="text-sm text-muted-foreground">This channel is not connected to this account. It may have been removed, or the link is out of date.</p>
      <DialogFooter><Button onClick={onClose}>Close</Button></DialogFooter></DialogContent>
    </Dialog>
  );
}
