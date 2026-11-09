export type Channel = "WhatsApp" | "Email" | "Website chat";

export interface DemoInquiry {
  id: string;
  channel: Channel;
  name: string;
  message: string;
}

/** Synthetic conversations for a fictional studio; shown labelled as illustrative. */
export const demoInquiries: DemoInquiry[] = [
  { id: "move", channel: "WhatsApp", name: "Maya Chen", message: "Can I move Thursday's appointment to Friday?" },
  { id: "hours", channel: "Website chat", name: "Visitor", message: "What time do you open on Saturdays?" },
  { id: "first", channel: "Email", name: "Daniel Okafor", message: "I'm booking my first visit. How long does it take?" },
  { id: "refund", channel: "Website chat", name: "Priya Nair", message: "Can I get a refund for last month's package?" },
  { id: "complaint", channel: "Email", name: "Tom Reilly", message: "I'm unhappy with how my last session went." },
  { id: "under16", channel: "WhatsApp", name: "Lena Fischer", message: "Do you treat sports injuries for under-16s?" },
];
