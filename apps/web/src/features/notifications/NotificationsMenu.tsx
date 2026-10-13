import { useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import { useWorkspace, useWorkspacePath } from "@/features/session/workspace";
import { relativeTime } from "@/shared/lib/format";
import { useToast } from "@/shared/ui/Toast";
import { errorText } from "@/shared/ui/States";
import { listNotifications, markNotificationRead, notificationKeys, type Notification } from "./api";
import styles from "./NotificationsMenu.module.css";

const POLL_MS = 60_000;

/** Bell button with unread count; opens a list that links each alert to its conversation. */
export function NotificationsMenu() {
  const workspace = useWorkspace();
  const path = useWorkspacePath();
  const navigate = useNavigate();
  const toast = useToast();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const panelId = useId();

  const notifications = useQuery({
    queryKey: notificationKeys.all(workspace.id),
    queryFn: () => listNotifications(workspace.id),
    refetchInterval: POLL_MS,
  });
  const markRead = useMutation({
    mutationFn: (id: string) => markNotificationRead(workspace.id, id),
    onSettled: () => client.invalidateQueries({ queryKey: notificationKeys.all(workspace.id) }),
  });

  useEffect(() => {
    if (!open) return;
    function onPointerDown(event: PointerEvent) {
      if (!containerRef.current?.contains(event.target as Node)) setOpen(false);
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") setOpen(false);
    }
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const items = notifications.data ?? [];
  const unread = items.filter((item) => !item.read_at).length;

  function openNotification(item: Notification) {
    setOpen(false);
    void navigate(path("inbox", item.conversation_id));
    if (!item.read_at) {
      markRead.mutate(item.id, { onError: (error) => { toast.error(errorText(error)); } });
    }
  }

  return (
    <div className={styles.container} ref={containerRef}>
      <button
        type="button"
        className={styles.trigger}
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={unread ? `Notifications, ${unread} unread` : "Notifications"}
        onClick={() => { setOpen((value) => !value); }}
      >
        <Bell size={17} aria-hidden />
        {unread ? <span className={styles.count}>{unread > 99 ? "99+" : unread}</span> : null}
      </button>
      {open ? (
        <div id={panelId} className={styles.panel}>
          <h2 className={styles.heading}>Notifications</h2>
          {notifications.isError ? (
            <p className={styles.empty}>{errorText(notifications.error)}</p>
          ) : items.length === 0 ? (
            <p className={styles.empty}>Nothing needs you right now. SLA alerts for your conversations appear here.</p>
          ) : (
            <ul className={styles.list}>
              {items.map((item) => (
                <li key={item.id}>
                  <button type="button" className={styles.item} data-unread={!item.read_at || undefined} onClick={() => { openNotification(item); }}>
                    <strong>{item.title}</strong>
                    <span>{item.body}</span>
                    <time dateTime={item.created_at}>{relativeTime(item.created_at)}</time>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      ) : null}
    </div>
  );
}
