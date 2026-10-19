import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { channelKeys, useChannelList } from "@/shared/api/channels";
import { useWorkspace } from "@/features/session/workspace";

/** channel_accounts.status (migrations/0003_channel_accounts.sql). */
export type ChannelStatus = "unverified" | "needs_attention" | "active" | "disabled";

/** Per-direction status of an email account (migrations/0030_email_directions.sql). */
export type DirectionStatus = "not_connected" | "connected" | "needs_attention";

/** An email account links its inbox (receive) and outbox (send) independently. */
export type EmailDirection = "inbox" | "outbox";

/** One direction's non-secret connection settings (internal/integrations/email Setup). */
export interface MailServerSetup {
  server: string;
  port: number;
  username: string;
}

export interface EmailSetup {
  inbox: MailServerSetup;
  outbox: MailServerSetup;
}

/** Passwords per direction. A blank value keeps the saved credential. */
export interface EmailSetupSecrets {
  inbox: string;
  outbox: string;
}

/**
 * WhatsApp Cloud settings as stored. The server keeps what was submitted, so
 * every field may be absent; api_version and base_url are operator overrides.
 */
export interface WhatsAppSettings {
  phone_number_id?: string;
  waba_id?: string;
  api_version?: string;
  base_url?: string;
}

/** Appearance options for the hosted Website chat widget. */
export interface WebsiteWidgetSettings {
  launcher_label: string;
  title: string;
  greeting: string;
  color: string;
  secondary_color: string;
  roundness: "rounded" | "soft" | "square";
  send_icon: "arrow-up" | "paper-plane" | "arrow-right";
}

/** Public website API settings. These values are public configuration, not credentials. */
export interface WebsiteSettings {
  allowed_origins: string[];
  widget?: WebsiteWidgetSettings;
}

export interface EmailChannelInput {
  address: string;
  name: string;
  email_setup: EmailSetup;
  email_credentials: EmailSetupSecrets;
}

export interface WhatsAppChannelInput {
  address: string;
  name: string;
  settings: WhatsAppSettings;
  /** Blank keeps the saved token when updating. */
  credentials: { whatsapp_access_token: string };
}

export interface WebsiteChannelInput {
  name: string;
  settings: WebsiteSettings;
}

export interface ChannelSaved {
  id: string;
  status: ChannelStatus;
  provider?: string;
}

export interface ChannelVerified {
  status: "connected";
  /** The verified direction, or "" for a whole-account check. */
  part: EmailDirection | "";
}

export interface WebsiteDiagnostics {
  last_seen_origin?: string;
  last_seen_at?: string;
  origin_rejections: number;
}

export interface EmailSyncResult {
  fetched: number;
  created: number;
  duplicates: number;
}

const channelPath = (id: string, action = "") => `/channels/${encodeURIComponent(id)}${action}`;

export function createEmailChannel(workspaceId: string, direction: EmailDirection, input: EmailChannelInput): Promise<ChannelSaved> {
  return request("/channels", { method: "POST", query: inWorkspace(workspaceId, { part: direction }), body: { channel: "email", ...input } });
}

export function updateEmailChannel(workspaceId: string, id: string, direction: EmailDirection, input: EmailChannelInput): Promise<ChannelSaved> {
  return request(channelPath(id), { method: "PATCH", query: inWorkspace(workspaceId, { part: direction }), body: { channel: "email", ...input } });
}

export function createWhatsAppChannel(workspaceId: string, input: WhatsAppChannelInput): Promise<ChannelSaved> {
  return request("/channels", { method: "POST", query: inWorkspace(workspaceId), body: { channel: "whatsapp", ...input } });
}

export function updateWhatsAppChannel(workspaceId: string, id: string, input: WhatsAppChannelInput): Promise<ChannelSaved> {
  return request(channelPath(id), { method: "PATCH", query: inWorkspace(workspaceId), body: { channel: "whatsapp", ...input } });
}

export function createWebsiteChannel(workspaceId: string, input: WebsiteChannelInput): Promise<ChannelSaved> {
  return request("/channels", { method: "POST", query: inWorkspace(workspaceId), body: { channel: "website", ...input } });
}

export function updateWebsiteChannel(workspaceId: string, id: string, input: WebsiteChannelInput): Promise<ChannelSaved> {
  return request(channelPath(id), { method: "PATCH", query: inWorkspace(workspaceId), body: { channel: "website", ...input } });
}

/** Tests the saved settings. Email verifies one direction; WhatsApp omits it. */
export function verifyChannel(workspaceId: string, id: string, direction?: EmailDirection): Promise<ChannelVerified> {
  return request(channelPath(id, "/verify"), { method: "POST", query: inWorkspace(workspaceId, { part: direction }) });
}

export function syncEmailChannel(workspaceId: string, id: string): Promise<EmailSyncResult> {
  return request(channelPath(id, "/sync"), { method: "POST", query: inWorkspace(workspaceId) });
}

export function getWebsiteDiagnostics(workspaceId: string,id:string):Promise<WebsiteDiagnostics> {
  return request(channelPath(id,"/website-diagnostics"),{query:inWorkspace(workspaceId)});
}

export function rotateWebsiteIdentitySecret(workspaceId:string,id:string):Promise<{secret:string}> {
  return request(channelPath(id,"/website-identity-secret"),{method:"POST",query:inWorkspace(workspaceId)});
}

export function useWebsiteDiagnostics(id:string) {
  const {id:workspaceId}=useWorkspace();
  return useQuery({queryKey:[...channelKeys.all(workspaceId),id,"website-diagnostics"],queryFn:()=>getWebsiteDiagnostics(workspaceId,id),enabled:Boolean(id)});
}

export function useRotateWebsiteIdentitySecret(id:string) {
  const {id:workspaceId}=useWorkspace();
  return useMutation({mutationFn:()=>rotateWebsiteIdentitySecret(workspaceId,id)});
}

export function useChannels() {
  const { id } = useWorkspace();
  return useChannelList(id);
}

interface SaveAndVerify<Input> {
  /** The account being edited, or undefined to create one. */
  accountId: string | undefined;
  input: Input;
}

/**
 * Saves then verifies one channel. `onSaved` runs once the account exists and
 * the channel list includes it, before verification, so a failed check is
 * retried against the same account instead of creating a duplicate.
 */
function useSaveAndVerify<Input>(
  save: (workspaceId: string, accountId: string | undefined, input: Input) => Promise<ChannelSaved>,
  verify: (workspaceId: string, accountId: string) => Promise<ChannelVerified>,
  onSaved: (accountId: string) => void,
) {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  const refresh = () => client.invalidateQueries({ queryKey: channelKeys.all(workspaceId) });
  return useMutation({
    mutationFn: async ({ accountId, input }: SaveAndVerify<Input>) => {
      const saved = await save(workspaceId, accountId, input);
      await refresh();
      onSaved(saved.id);
      return verify(workspaceId, saved.id);
    },
    onSettled: refresh,
  });
}

export function useLinkEmailDirection(direction: EmailDirection, onSaved: (accountId: string) => void) {
  return useSaveAndVerify<EmailChannelInput>(
    (workspaceId, accountId, input) =>
      accountId ? updateEmailChannel(workspaceId, accountId, direction, input) : createEmailChannel(workspaceId, direction, input),
    (workspaceId, accountId) => verifyChannel(workspaceId, accountId, direction),
    onSaved,
  );
}

export function useConnectWhatsApp(onSaved: (accountId: string) => void) {
  return useSaveAndVerify<WhatsAppChannelInput>(
    (workspaceId, accountId, input) =>
      accountId ? updateWhatsAppChannel(workspaceId, accountId, input) : createWhatsAppChannel(workspaceId, input),
    (workspaceId, accountId) => verifyChannel(workspaceId, accountId),
    onSaved,
  );
}

/** Saves website API settings without a provider verification step. */
export function useSaveWebsiteChannel(onSaved: (accountId: string) => void) {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ accountId, input }: SaveAndVerify<WebsiteChannelInput>) =>
      accountId ? updateWebsiteChannel(workspaceId, accountId, input) : createWebsiteChannel(workspaceId, input),
    onSuccess: async (saved) => {
      await client.invalidateQueries({ queryKey: channelKeys.all(workspaceId) });
      onSaved(saved.id);
    },
  });
}

/** Re-tests saved settings without changing them. */
export function useVerifyChannel() {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ accountId, direction }: { accountId: string; direction?: EmailDirection }) =>
      verifyChannel(workspaceId, accountId, direction),
    onSettled: () => client.invalidateQueries({ queryKey: channelKeys.all(workspaceId) }),
  });
}

/**
 * Fetches new mail for one inbox. A sync can create conversations, contacts
 * and activity anywhere in the workspace, so every workspace query is refreshed.
 */
export function useSyncEmailChannel() {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (accountId: string) => syncEmailChannel(workspaceId, accountId),
    onSuccess: () => client.invalidateQueries({ predicate: (query) => query.queryKey.includes(workspaceId) }),
  });
}
