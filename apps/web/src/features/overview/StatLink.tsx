import { Link } from "react-router";
import { ArrowUpRight } from "lucide-react";
import styles from "./StatLink.module.css";

interface StatLinkProps {
  label: string;
  /** Pre-formatted; "—" while unknown. */
  value: string;
  detail: string;
  to: string;
  tone?: "warning" | "danger";
}

/** A headline count that opens the list it counts. */
export function StatLink({ label, value, detail, to, tone }: StatLinkProps) {
  return (
    <Link to={to} className={styles.stat} data-tone={tone}>
      <span className={styles.label}>{label}</span>
      <strong className={styles.value}>{value}</strong>
      <span className={styles.detail}>{detail}</span>
      <ArrowUpRight size={16} aria-hidden className={styles.icon} />
    </Link>
  );
}
