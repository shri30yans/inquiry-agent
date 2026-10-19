import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { EmptyState } from "@/shared/ui/empty-state";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/shared/ui/sheet";
import { useUpdateConversation } from "@/features/inbox/queries";
import { useInboxRoute } from "@/features/inbox/useInboxRoute";
import { InboxList } from "@/features/inbox/InboxList";
import { InboxSidebar } from "./InboxSidebar";
import { InboxThread } from "@/features/inbox/InboxThread";
import { CustomerPanel } from "./CustomerPanel";

export function InboxPage() {
  const { conversationId, filters, setFilters, conversationHref } = useInboxRoute();
  const navigate = useNavigate();
  const searchRef = useRef<HTMLInputElement>(null);
  const [helpOpen, setHelpOpen] = useState(false);
  const [customerOpen, setCustomerOpen] = useState(true);
  const [mobileCustomerOpen, setMobileCustomerOpen] = useState(false);
  const updateConversation = useUpdateConversation(conversationId);
  const updateStatus = updateConversation.mutate;
  const [shortcutError, setShortcutError] = useState("");
  const showCustomer = Boolean(conversationId) && customerOpen;

  useEffect(() => {
    function handleKey(event: KeyboardEvent) {
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      const editing = target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement || target?.isContentEditable;
      if (helpOpen) { if (event.key === "Escape") setHelpOpen(false); return; }
      if (event.key === "?" && !editing) { event.preventDefault(); setHelpOpen(true); return; }
      if (editing) return;
      if (event.key === "/") { event.preventDefault(); searchRef.current?.focus(); }
      if (event.key === "j" || event.key === "k") {
        event.preventDefault();
        const rows = [...document.querySelectorAll<HTMLAnchorElement>("[data-conversation-link]")];
        if (!rows.length) return;
        const current = rows.findIndex((row) => row.getAttribute("aria-current") === "page");
        const next = event.key === "j" ? Math.min(rows.length - 1, current + 1) : Math.max(0, current < 0 ? rows.length - 1 : current - 1);
        const href = rows[next]?.getAttribute("href");
        if (href) void navigate(href);
      }
      if (event.key === "r" && conversationId) { event.preventDefault(); document.querySelector<HTMLElement>("[data-reply-composer]")?.focus(); }
      if (event.key === "e" && conversationId) { event.preventDefault(); updateStatus({ status: "resolved" }, { onError: (error) => { setShortcutError(error instanceof Error ? error.message : "Could not resolve conversation."); } }); }
      if (event.key === "a" && conversationId) { event.preventDefault(); document.getElementById("conversation-assignee")?.focus(); }
    }
    window.addEventListener("keydown", handleKey);
    return () => { window.removeEventListener("keydown", handleKey); };
  }, [conversationId, helpOpen, navigate, updateStatus]);

  return <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background min-[901px]:flex-row">
    <InboxSidebar />
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      {shortcutError && <p role="alert" className="border-b border-destructive/30 px-4 py-2 text-sm text-destructive">{shortcutError}</p>}
      <div className={`grid min-h-0 flex-1 grid-cols-1 ${showCustomer ? "md:grid-cols-[minmax(17rem,0.8fr)_minmax(24rem,1.65fr)] min-[1200px]:grid-cols-[minmax(17rem,0.78fr)_minmax(26rem,1.45fr)_minmax(17rem,0.78fr)]" : "md:grid-cols-[minmax(17rem,0.8fr)_minmax(24rem,1.65fr)]"}`} data-selected={Boolean(conversationId)}>
        <section className={`${conversationId ? "hidden md:flex" : "flex"} min-h-0 min-w-0 flex-col border-r border-border bg-card`} aria-label="Conversation list">
          <InboxList filters={filters} selectedId={conversationId} hrefFor={conversationHref} onFiltersChange={setFilters} searchRef={searchRef} onOpenHelp={() => { setHelpOpen(true); }} />
        </section>
        {conversationId ? <section className="flex min-h-0 min-w-0 flex-col bg-background" aria-label="Conversation thread"><InboxThread conversationId={conversationId} backHref={conversationHref("")} onShowCustomer={() => { setMobileCustomerOpen(true); }} customerOpen={customerOpen} onToggleCustomer={() => { setCustomerOpen((open) => !open); }} /></section> : <div className="hidden min-h-0 items-center justify-center bg-background p-8 md:flex"><EmptyState title="Select a conversation" description="Choose a conversation from the list to read the thread and reply." /></div>}
        {conversationId && customerOpen && <aside className="hidden min-h-0 min-w-0 flex-col overflow-y-auto border-l border-border bg-card min-[1200px]:flex" aria-label="Customer panel"><CustomerPanel conversationId={conversationId} /></aside>}
      </div>
    </div>
    <Sheet open={mobileCustomerOpen} onOpenChange={setMobileCustomerOpen}><SheetContent className="w-[min(100vw,28rem)] overflow-y-auto"><SheetHeader className="mb-4"><SheetTitle>Customer</SheetTitle><SheetDescription>CRM context for this conversation</SheetDescription></SheetHeader>{conversationId && <CustomerPanel conversationId={conversationId} />}</SheetContent></Sheet>
    <Dialog open={helpOpen} onOpenChange={setHelpOpen}><DialogContent><DialogHeader><DialogTitle>Inbox shortcuts</DialogTitle><DialogDescription>Use these keys when focus is outside an input.</DialogDescription></DialogHeader><dl className="grid grid-cols-[4rem_1fr] gap-x-4 gap-y-2 text-sm"><dt className="font-mono">j / k</dt><dd>Move down or up the conversation list</dd><dt className="font-mono">r</dt><dd>Focus the reply composer</dd><dt className="font-mono">e</dt><dd>Resolve the conversation</dd><dt className="font-mono">a</dt><dd>Focus the assignee picker</dd><dt className="font-mono">/</dt><dd>Search conversations</dd><dt className="font-mono">?</dt><dd>Show this help</dd></dl></DialogContent></Dialog>
    <div className="sr-only" aria-live="polite">{customerOpen ? "Customer panel expanded" : "Customer panel collapsed"}</div>
  </div>;
}
