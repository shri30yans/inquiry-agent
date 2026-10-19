import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { ErrorState } from "@/shared/ui/error-state";
import { Popover, PopoverContent, PopoverTrigger } from "@/shared/ui/popover";
import { ScrollArea } from "@/shared/ui/scroll-area";
import { listNotifications, markNotificationRead, notificationKeys } from "./api";

const POLL_MS = 60_000;

export function NotificationsMenu() {
  const workspace = useWorkspace();
  const path = useAccountPath();
  const navigate = useNavigate();
  const client = useQueryClient();
  const notifications = useQuery({ queryKey: notificationKeys.all(workspace.id), queryFn: () => listNotifications(workspace.id), refetchInterval: POLL_MS });
  const markRead = useMutation({ mutationFn: (id: string) => markNotificationRead(workspace.id, id), onSettled: () => client.invalidateQueries({ queryKey: notificationKeys.all(workspace.id) }) });
  const items = notifications.data ?? [];
  const unread = items.filter((item) => !item.read_at).length;

  function open(id: string, conversationId: string, isRead: boolean) {
    void navigate(path("inbox", conversationId));
    if (!isRead) markRead.mutate(id);
  }

  return <Popover><PopoverTrigger asChild><Button variant="ghost" size="icon" aria-label={unread ? `Notifications, ${unread} unread` : "Notifications"}><Bell />{unread > 0 && <span className="absolute right-0 top-0 rounded-full bg-primary px-1 text-[10px] leading-4 text-primary-foreground">{unread > 99 ? "99+" : unread}</span>}</Button></PopoverTrigger>
    <PopoverContent align="end" className="w-[min(24rem,calc(100vw-2rem))] p-0"><header className="border-b border-border px-4 py-3"><h2 className="font-semibold">Notifications</h2></header>
      <ScrollArea className="max-h-[min(70vh,32rem)]">{notifications.isPending ? <p className="p-5 text-sm text-muted-foreground" role="status">Loading notifications…</p> : notifications.isError ? <div className="p-4"><ErrorState title="Notifications could not be loaded" error={notifications.error} onRetry={() => { void notifications.refetch(); }} /></div> : items.length === 0 ? <p className="p-5 text-sm text-muted-foreground">Nothing needs you right now.</p> : <ul className="divide-y divide-border">{items.map((item) => <li key={item.id}><button type="button" className="grid w-full gap-1 px-4 py-3 text-left hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" onClick={() => { open(item.id, item.conversation_id, Boolean(item.read_at)); }}><span className="flex items-center gap-2"><span className={`size-2 rounded-full ${item.read_at ? "bg-muted-foreground/30" : "bg-primary"}`} aria-label={item.read_at ? "Read" : "Unread"} /><strong className="text-sm">{item.title}</strong></span><span className="pl-4 text-sm text-muted-foreground">{item.body}</span><time className="pl-4 text-xs text-muted-foreground" dateTime={item.created_at}>{new Date(item.created_at).toLocaleString()}</time></button></li>)}</ul>}</ScrollArea>
      {markRead.isError && <p role="alert" className="border-t border-border px-4 py-2 text-sm text-destructive">Could not mark this notification read.</p>}
    </PopoverContent>
  </Popover>;
}
