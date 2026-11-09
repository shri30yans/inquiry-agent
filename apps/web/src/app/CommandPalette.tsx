import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { Bot, Search, Settings, Users } from "lucide-react";
import { toast } from "sonner";
import { usePresenceStatus } from "@/features/team/presence";
import { assistantSections } from "@/features/handling/navigation";
import { navigation, peopleSections, settingsSections } from "./navigation";
import { accountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { DialogTitle } from "@/shared/ui/dialog";
import { Command, CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator } from "@/shared/ui/command";

export function CommandPalette({ compact = false }: { compact?: boolean }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const navigate = useNavigate();
  const setPresence = usePresenceStatus();

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setOpen((value) => !value);
      }
      const target = event.target;
      const isEditing = target instanceof HTMLElement && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));
      if (!event.metaKey && !event.ctrlKey && !event.altKey && event.key === "/" && !isEditing) {
        event.preventDefault();
        setOpen(true);
      }
    }
    window.addEventListener("keydown", handle);
    return () => { window.removeEventListener("keydown", handle); };
  }, []);

  const searchable = [
    ...navigation,
    ...peopleSections.filter((item) => item.to !== "people").map((item) => ({ label: `People · ${item.label}`, to: item.to, icon: Users })),
    ...assistantSections.filter((item) => item.to !== "assistant").map((item) => ({ label: `Assistant · ${item.label}`, to: item.to, icon: Bot })),
    ...settingsSections.map((item) => ({ label: `Settings · ${item.label}`, to: item.to, icon: Settings })),
  ];

  function go(to: string) {
    void navigate(accountPath(...to.split("/")));
    setOpen(false);
    setQuery("");
  }

  function searchConversations() {
    const term = query.trim();
    void navigate(`${accountPath("inbox")}${term ? `?q=${encodeURIComponent(term)}` : ""}`);
    setOpen(false);
    setQuery("");
  }

  return (
    <>
      <Button variant={compact ? "ghost" : "outline"} size={compact ? "icon" : "default"} className={compact ? "size-8 text-muted-foreground" : "h-9 gap-2 px-3 text-sm text-muted-foreground"} onClick={() => { setOpen(true); }} aria-label="Open command palette">
        <Search size={15} aria-hidden />{!compact && <><span className="hidden sm:inline">Search or jump to…</span><kbd className="ml-2 rounded border border-border px-1.5 text-xs">⌘K</kbd></>}
      </Button>
      <CommandDialog open={open} onOpenChange={(next) => {
        setOpen(next);
        if (!next) setQuery("");
      }}>
        <DialogTitle className="sr-only">Search Inquiry</DialogTitle>
        <Command shouldFilter>
          <CommandInput value={query} onValueChange={setQuery} placeholder="Search pages or conversations…" />
          <CommandList>
            <CommandEmpty>No matching destinations. Search conversations below.</CommandEmpty>
            <CommandGroup heading="Jump to">
              {searchable.map((item) => <CommandItem key={`${item.to}-${item.label}`} value={item.label} onSelect={() => { go(item.to); }}>
                <item.icon size={16} className="mr-2" aria-hidden />{item.label}
              </CommandItem>)}
            </CommandGroup>
            <CommandSeparator />
            <CommandGroup heading="Actions">
              <CommandItem value="Open attention queue" onSelect={() => { go("inbox/attention"); }}><Search size={16} className="mr-2" aria-hidden />Open attention queue</CommandItem>
              <CommandItem value="Set availability Away" onSelect={() => {
                setPresence.mutate("away", {
                  onSuccess: () => { setOpen(false); setQuery(""); },
                  onError: () => { toast.error("Availability could not be updated."); },
                });
              }}><Users size={16} className="mr-2" aria-hidden />Set availability Away</CommandItem>
            </CommandGroup>
            <CommandSeparator />
            <CommandGroup heading="Search">
              <CommandItem value={`Search conversations ${query}`} onSelect={searchConversations}>
                <Search size={16} className="mr-2" aria-hidden />{query.trim() ? `Search conversations for “${query.trim()}”` : "Search conversations in Inbox"}
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </CommandDialog>
    </>
  );
}
