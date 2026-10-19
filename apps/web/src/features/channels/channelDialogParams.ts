import { useCallback } from "react";
import { useSearchParams } from "react-router";
import type { ChannelKind } from "@/shared/api/channelTypes";

/** Which channel dialog the URL asks for: a new connection or an existing account. */
export type ChannelDialogTarget = { mode: "connect"; kind: ChannelKind } | { mode: "edit"; id: string } | null;

const CONNECT = "connect";
const CHANNEL = "channel";

export function parseChannelDialog(params: URLSearchParams): ChannelDialogTarget {
  const id = params.get(CHANNEL)?.trim();
  if (id) return { mode: "edit", id };
  const kind = params.get(CONNECT);
  if (kind === "email" || kind === "whatsapp" || kind === "website") return { mode: "connect", kind };
  return null;
}

export function channelDialogParams(target: ChannelDialogTarget): Record<string, string> {
  if (!target) return {};
  return target.mode === "edit" ? { [CHANNEL]: target.id } : { [CONNECT]: target.kind };
}

/** Keeps the open channel dialog in the URL so it survives refresh and can be shared. */
export function useChannelDialog() {
  const [params, setParams] = useSearchParams();
  const target = parseChannelDialog(params);
  const open = useCallback(
    (next: ChannelDialogTarget, options: { replace?: boolean } = {}) => {
      setParams(channelDialogParams(next), { replace: options.replace ?? false });
    },
    [setParams],
  );
  return { target, open };
}
