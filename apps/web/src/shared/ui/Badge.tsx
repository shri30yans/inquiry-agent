import type { ReactNode } from "react";
import styles from "./Badge.module.css";

export type Tone = "neutral" | "success" | "warning" | "danger" | "info";

interface BadgeProps {
  tone?: Tone;
  children: ReactNode;
}

/** A short status label. Tone follows the shared colour meaning. */
export function Badge({ tone = "neutral", children }: BadgeProps) {
  return <span className={[styles.badge, styles[tone]].join(" ")}>{children}</span>;
}
