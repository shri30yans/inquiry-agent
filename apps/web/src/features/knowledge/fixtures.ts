import type { KnowledgeItem } from "./api";

/** Builds a knowledge item for tests. */
export function knowledgeItem(overrides: Partial<KnowledgeItem> = {}): KnowledgeItem {
  return {
    id: "k1",
    series_id: "s1",
    version: 1,
    supersedes_id: null,
    kind: "faq",
    title: "Delivery time",
    body: "Orders arrive in 3 to 5 working days.",
    source_label: "Shipping policy",
    source_url: "",
    tags: ["shipping"],
    status: "published",
    approved_by: "u1",
    approved_at: "2026-09-01T10:00:00Z",
    expires_at: null,
  review_by: null,
    created_at: "2026-09-01T09:00:00Z",
    updated_at: "2026-09-01T10:00:00Z",
    ...overrides,
  };
}
