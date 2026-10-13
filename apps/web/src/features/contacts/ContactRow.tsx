import { Link } from "react-router";
import { relativeTime } from "@/shared/lib/format";
import type { ContactListItem } from "./api";
import { contactName } from "./contactForm";
import styles from "./ContactDirectory.module.css";

interface ContactRowProps {
  contact: ContactListItem;
  selected: boolean;
  href: string;
}

export function ContactRow({ contact, selected, href }: ContactRowProps) {
  const conversations = `${contact.conversation_count} ${contact.conversation_count === 1 ? "conversation" : "conversations"}`;
  return (
    <Link className={styles.row} to={href} aria-current={selected ? "page" : undefined}>
      <span className={styles.name}>{contactName(contact)}</span>
      <span className={styles.meta}>
        {contact.display_name && contact.company ? `${contact.company} · ` : ""}
        {conversations}
        {contact.last_active_at ? ` · active ${relativeTime(contact.last_active_at)}` : ""}
      </span>
      {contact.tags.length ? (
        <span className={styles.tags}>
          {contact.tags.slice(0, 3).map((tag) => (
            <span key={tag} className={styles.tag}>
              {tag}
            </span>
          ))}
          {contact.tags.length > 3 ? <span className={styles.more}>+{contact.tags.length - 3}</span> : null}
        </span>
      ) : null}
    </Link>
  );
}
