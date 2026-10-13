import { createContext, use, useCallback, useMemo, useRef, useState, type ReactNode } from "react";
import styles from "./Toast.module.css";

type ToastTone = "success" | "error";

interface ToastMessage {
  id: number;
  tone: ToastTone;
  text: string;
}

interface ToastApi {
  success: (text: string) => void;
  error: (text: string) => void;
}

const ToastContext = createContext<ToastApi | null>(null);
const DISPLAY_MS = 4000;

/** Announces the outcome of an action. Errors stay visible longer than successes. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [messages, setMessages] = useState<ToastMessage[]>([]);
  const nextId = useRef(0);

  const show = useCallback((tone: ToastTone, text: string) => {
    nextId.current += 1;
    const id = nextId.current;
    setMessages((current) => [...current.slice(-2), { id, tone, text }]);
    setTimeout(
      () => {
        setMessages((current) => current.filter((message) => message.id !== id));
      },
      tone === "error" ? DISPLAY_MS * 2 : DISPLAY_MS,
    );
  }, []);

  const api = useMemo<ToastApi>(
    () => ({ success: (text) => { show("success", text); }, error: (text) => { show("error", text); } }),
    [show],
  );

  return (
    <ToastContext value={api}>
      {children}
      <div className={styles.region} role="status" aria-live="polite">
        {messages.map((message) => (
          <div key={message.id} className={[styles.toast, styles[message.tone]].join(" ")}>
            {message.text}
          </div>
        ))}
      </div>
    </ToastContext>
  );
}

export function useToast(): ToastApi {
  const api = use(ToastContext);
  if (!api) throw new Error("useToast must be used inside ToastProvider");
  return api;
}
