import type { Lead } from "./api";

/** A complete lead for tests; override only what a test cares about. */
export function testLead(overrides: Partial<Lead> = {}): Lead {
  return {
    id: "8f0c1f5e-1d0e-4b1e-9b8a-6e0c0d1f2a3b",
    title: "Website redesign",
    contact_name: "Jordan Lee",
    contact_email: "jordan@example.com",
    company: "Acme Co.",
    value_minor: 125000,
    currency: "USD",
    stage: "new",
    owner_user_id: null,
    owner_name: "",
    conversation_id: null,
    conversation_subject: "",
    next_step: "",
    follow_up_at: null,
    loss_reason: "",
    created_at: "2026-10-01T10:00:00Z",
    updated_at: "2026-10-02T10:00:00Z",
    ...overrides,
  };
}
