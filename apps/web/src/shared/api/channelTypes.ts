export type ChannelKind = "email" | "whatsapp" | "website";

export interface Channel {
  id: string;
  channel: ChannelKind;
  provider: string;
  status: "unverified" | "needs_attention" | "active" | "disabled";
  name: string;
  address: string;
  capabilities: Record<string, unknown>;
  created_at: string;
  inbox_status: "not_connected" | "connected" | "needs_attention";
  outbox_status: "not_connected" | "connected" | "needs_attention";
  handling_policy_id: string;
  handling_policy_name: string;
  handling_response_mode: "human" | "draft_only" | "safe_auto";
  handling_agent_id: string | null;
  handling_agent_name: string | null;
  email_setup?: {
    inbox: { server: string; port: number; username: string };
    outbox: { server: string; port: number; username: string };
  };
  settings?:
    | {
        phone_number_id?: string;
        waba_id?: string;
        api_version?: string;
        base_url?: string;
      }
    | {
        allowed_origins: string[];
        widget?: {
          launcher_label: string;
          title: string;
          greeting: string;
          color: string;
          secondary_color: string;
          roundness: "rounded" | "soft" | "square";
          send_icon: "arrow-up" | "paper-plane" | "arrow-right";
        };
      };
}
