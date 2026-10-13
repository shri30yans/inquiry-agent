import { useMemo } from "react";
import { useChannels } from "@/features/channels/api";
import { MESSAGE_CHANNELS, type MessageChannel } from "./definition";

/**
 * Message channels with at least one active account. The server requires this
 * before it will generate for or publish on a channel.
 */
export function useConnectedChannels() {
  const channels = useChannels();
  const connected = useMemo<MessageChannel[]>(() => {
    const active = new Set((channels.data ?? []).filter((account) => account.status === "active").map((account) => account.channel));
    return MESSAGE_CHANNELS.filter((channel) => active.has(channel));
  }, [channels.data]);
  return { connected, isPending: channels.isPending, isError: channels.isError };
}
