import { useWebsiteEmailReceipt } from "./queries";

export function WebsiteEmailReceipt({ conversationId }: { conversationId: string }) {
  const receipt = useWebsiteEmailReceipt(conversationId);
  const state = receipt.data?.receipt?.state;
  if (!state) return null;
  const label = state === "queued" ? "Visitor emailed · Queued" : state === "sent" ? "Visitor emailed · Sent" : "Visitor emailed · Failed";
  return <p className="mx-4 mt-2 text-xs text-muted-foreground" role="status">{label}</p>;
}
