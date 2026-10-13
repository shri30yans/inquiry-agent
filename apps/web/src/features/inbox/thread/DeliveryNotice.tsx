import { AlertTriangle, X } from "lucide-react";
import { IconButton } from "@/shared/ui/Button";
import type { DeliveryResponse } from "../api";
import styles from "./DeliveryNotice.module.css";

/** Explains a 202 reply outcome: the send needs a person to check it before anything is retried. */
export function DeliveryNotice({ response, onDismiss }: { response: DeliveryResponse; onDismiss: () => void }) {
  const unknown = response.state === "unknown";
  return (
    <div className={styles.notice} role="alert">
      <AlertTriangle size={18} aria-hidden className={styles.icon} />
      <div className={styles.text}>
        <p className={styles.title}>{unknown ? "We could not confirm this reply was delivered" : "Your reply was sent, with a problem"}</p>
        <p>
          {unknown
            ? "Do not send it again yet. Check with the provider, then record the outcome on the message marked “Delivery unknown”."
            : response.warning}
        </p>
      </div>
      <IconButton label="Dismiss" onClick={onDismiss}>
        <X size={16} aria-hidden />
      </IconButton>
    </div>
  );
}
