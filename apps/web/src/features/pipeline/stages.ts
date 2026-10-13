import type { LeadStage } from "./api";

export interface StageInfo {
  id: LeadStage;
  label: string;
  hint: string;
}

/** Pipeline stages in board order. */
export const STAGES: readonly StageInfo[] = [
  { id: "new", label: "New", hint: "Just arrived" },
  { id: "qualified", label: "Qualified", hint: "A good fit" },
  { id: "proposal", label: "Proposal", hint: "Offer in progress" },
  { id: "negotiation", label: "Negotiation", hint: "Working through details" },
  { id: "won", label: "Won", hint: "Closed successfully" },
  { id: "lost", label: "Lost", hint: "Closed without a sale" },
];

export function isLeadStage(value: string): value is LeadStage {
  return STAGES.some((stage) => stage.id === value);
}

export function stageLabel(stage: LeadStage): string {
  return STAGES.find((item) => item.id === stage)?.label ?? stage;
}

/** Won and lost leads are closed: they no longer count toward active value. */
export function isClosed(stage: LeadStage): boolean {
  return stage === "won" || stage === "lost";
}
