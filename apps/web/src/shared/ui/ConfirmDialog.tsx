import type { ReactNode } from "react";
import { Button } from "./Button";
import { Dialog } from "./Dialog";

interface ConfirmDialogProps {
  open: boolean;
  title: string;
  /** What will happen, stated plainly. */
  children: ReactNode;
  /** The action's verb, e.g. "Publish" or "Delete". */
  confirmLabel: string;
  pending?: boolean;
  /** Use "danger" for destructive or irreversible actions. */
  tone?: "primary" | "danger";
  onConfirm: () => void;
  onClose: () => void;
}

/** Asks before a consequential action. Cancel comes first; the confirming action is last and explicit. */
export function ConfirmDialog({ open, title, children, confirmLabel, pending = false, tone = "primary", onConfirm, onClose }: ConfirmDialogProps) {
  return (
    <Dialog
      open={open}
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            Cancel
          </Button>
          <Button variant={tone} onClick={onConfirm} pending={pending}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      {children}
    </Dialog>
  );
}
