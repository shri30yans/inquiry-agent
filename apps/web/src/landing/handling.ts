/** The three outcomes of handling. Exactly one applies to every message. */
export type HandlingPath = "answered" | "approval" | "person";

export interface Resolution {
  path: HandlingPath;
  /** How the path was chosen, in the product's own vocabulary. */
  method: string;
  /** The reply sent (answered) or proposed (approval). Absent when a person takes over. */
  reply?: string;
  reason: string;
  sources: string[];
  assignee?: string;
}

interface Rule {
  keywords: string[];
  resolution: Resolution;
}

/**
 * Illustrative handling for a fictional studio. Order is the product's order:
 * people-only topics first, then approval topics, then known answers; anything
 * unmatched goes to a person instead of being guessed.
 */
const rules: Rule[] = [
  {
    keywords: ["unhappy", "complaint", "disappointed", "angry"],
    resolution: {
      path: "person",
      method: "Escalation rule",
      reason: "Complaints are never answered automatically. The full conversation goes to a teammate.",
      sources: [],
      assignee: "Sam",
    },
  },
  {
    keywords: ["refund", "money back"],
    resolution: {
      path: "approval",
      method: "Approval rule",
      reply: "I'm sorry the package didn't work out. I've asked the team to review your refund request and we'll reply within one working day.",
      reason: "Refunds need a teammate's approval before anything is sent.",
      sources: ["Refund policy"],
    },
  },
  {
    keywords: ["move", "reschedule", "change my appointment", "cancel"],
    resolution: {
      path: "answered",
      method: "Known answer",
      reply: "Yes. Appointments can be changed free of charge up to 24 hours before. Reply with a time that suits you and we'll confirm it.",
      reason: "Matched an approved known answer, so it was sent without the Agent.",
      sources: ["Booking policy"],
    },
  },
  {
    keywords: ["open", "hours", "opening"],
    resolution: {
      path: "answered",
      method: "Known answer",
      reply: "We're open Monday to Saturday, 9am to 6pm, and closed on Sundays.",
      reason: "Matched an approved known answer, so it was sent without the Agent.",
      sources: ["Opening hours"],
    },
  },
  {
    keywords: ["first visit", "new patient", "first appointment", "first session"],
    resolution: {
      path: "answered",
      method: "Agent · approved knowledge",
      reply: "A first visit takes 45 minutes and starts with an assessment. You can find the fee in our price list.",
      reason: "The Agent answered only from published knowledge and cited it.",
      sources: ["First visit guide", "Price list"],
    },
  },
];

const unmatched: Resolution = {
  path: "person",
  method: "No approved source",
  reason: "Nothing approved covers this, so the Agent does not guess. A teammate gets the question.",
  sources: [],
  assignee: "Sam",
};

/** Pick the one path for a message. Deterministic: the same text always resolves the same way. */
export function resolveMessage(message: string): Resolution {
  const text = message.toLowerCase();
  return rules.find((rule) => rule.keywords.some((keyword) => text.includes(keyword)))?.resolution ?? unmatched;
}
