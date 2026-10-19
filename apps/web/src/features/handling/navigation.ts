import type { SectionItem } from "@/shared/ui/section-navigation";

export const assistantSections: SectionItem[] = [
  { label: "Overview", to: "assistant", end: true },
  { label: "Rules", to: "assistant/rules" },
  { label: "Reply behavior", to: "assistant/policies" },
  { label: "Escalations", to: "assistant/escalations" },
  { label: "Agents", to: "assistant/agents" },
  { label: "Test lab", to: "assistant/test" },
  { label: "Knowledge", to: "assistant/knowledge" },
  { label: "Replies", to: "assistant/replies" },
];
