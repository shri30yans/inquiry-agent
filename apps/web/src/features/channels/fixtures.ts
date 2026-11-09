import type { Channel } from "@/shared/api/channelTypes";

export function emailChannel(overrides: Partial<Channel> = {}): Channel {
  return {
    id: "22222222-2222-4222-8222-222222222222",
    channel: "email",
    provider: "imap_smtp",
    status: "active",
    name: "Support",
    address: "support@example.com",
    capabilities: {},
    created_at: "2026-10-01T10:00:00Z",
    inbox_status: "connected",
    outbox_status: "not_connected",
    handling_policy_id: "55555555-5555-4555-8555-555555555555",
    handling_policy_name: "Default human handling",
    handling_response_mode: "human",
    handling_agent_id: null,
    handling_agent_name: null,
    email_setup: {
      inbox: { server: "imap.example.com", port: 993, username: "support@example.com" },
      outbox: { server: "", port: 587, username: "support@example.com" },
    },
    ...overrides,
  };
}

export function whatsAppChannel(overrides: Partial<Channel> = {}): Channel {
  return {
    id: "33333333-3333-4333-8333-333333333333",
    channel: "whatsapp",
    provider: "whatsapp_cloud",
    status: "unverified",
    name: "Sales",
    address: "+14155552671",
    capabilities: {},
    created_at: "2026-10-01T10:00:00Z",
    inbox_status: "not_connected",
    outbox_status: "not_connected",
    handling_policy_id: "55555555-5555-4555-8555-555555555555",
    handling_policy_name: "Default human handling",
    handling_response_mode: "human",
    handling_agent_id: null,
    handling_agent_name: null,
    settings: { phone_number_id: "1234567890", waba_id: "987", api_version: "v26.0" },
    ...overrides,
  };
}

export function websiteChannel(overrides: Partial<Channel> = {}): Channel {
  return {
    id: "44444444-4444-4444-8444-444444444444",
    channel: "website",
    provider: "website_api",
    status: "active",
    name: "Customer support",
    address: "website-44444444-4444-4444-8444-444444444444",
    capabilities: {},
    created_at: "2026-10-01T10:00:00Z",
    inbox_status: "not_connected",
    outbox_status: "not_connected",
    handling_policy_id: "55555555-5555-4555-8555-555555555555",
    handling_policy_name: "Default human handling",
    handling_response_mode: "human",
    handling_agent_id: null,
    handling_agent_name: null,
    settings: { allowed_origins: ["https://shop.example.com"] },
    ...overrides,
  };
}
