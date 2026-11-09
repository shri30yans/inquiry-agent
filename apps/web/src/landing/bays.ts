import type { HandlingPath } from "./handling";

interface Bay {
  label: string;
  caption: string;
  /** Tinted field the slips sit in. Semantic tokens only, so dark mode and contrast stay owned by the theme. */
  field: string;
  plate: string;
}

export const bays: Record<HandlingPath, Bay> = {
  answered: {
    label: "Answered",
    caption: "Sent from approved knowledge",
    field: "bg-success-muted",
    plate: "bg-success text-primary-foreground",
  },
  approval: {
    label: "Awaiting approval",
    caption: "Draft ready for a teammate",
    field: "bg-ai-muted",
    plate: "bg-ai text-ai-foreground",
  },
  person: {
    label: "With a person",
    caption: "Handed off with context",
    field: "bg-warning-muted",
    plate: "bg-warning text-primary-foreground",
  },
};

export const bayOrder: HandlingPath[] = ["answered", "approval", "person"];
