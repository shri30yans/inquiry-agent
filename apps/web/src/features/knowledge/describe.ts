import type { Tone } from "@/shared/ui/Badge";
import type { KnowledgeItem, KnowledgeKind, KnowledgeStatus } from "./api";

export const kindLabels: Record<KnowledgeKind, string> = {
  faq: "FAQ",
  policy: "Policy",
  pricing: "Pricing",
  product: "Product",
  service: "Service",
  hours: "Business hours",
  other: "Other",
};

export const statusLabels: Record<KnowledgeStatus, string> = { draft: "Draft", published: "Published", archived: "Archived" };

export const statusTones: Record<KnowledgeStatus, Tone> = { draft: "info", published: "success", archived: "neutral" };

export function isExpired(item: Pick<KnowledgeItem, "expires_at">, now: Date = new Date()): boolean {
  if (!item.expires_at) return false;
  const expires = new Date(item.expires_at).getTime();
  return !Number.isNaN(expires) && expires <= now.getTime();
}

/** Published and unexpired: the only facts the reply assistant may cite. */
export function isCitable(item: Pick<KnowledgeItem, "status" | "expires_at">, now: Date = new Date()): boolean {
  return item.status === "published" && !isExpired(item, now);
}
