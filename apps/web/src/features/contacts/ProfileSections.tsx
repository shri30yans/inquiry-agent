import type { ReactNode } from "react";
import { Link } from "react-router";
import { useWorkspacePath } from "@/features/session/workspace";
import { Badge } from "@/shared/ui/Badge";
import { dateTime } from "@/shared/lib/format";
import type { ContactConversation, ContactIdentity, CustomFields } from "./api";
import { displayValue } from "./customFields";
import { CHANNEL, IDENTITY_KIND, IDENTITY_VERIFIER, STATUS } from "./labels";
import styles from "./ContactProfile.module.css";

export function ProfileSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className={styles.section}>
      <h3 className={styles.sectionTitle}>{title}</h3>
      {children}
    </section>
  );
}

export function IdentityList({ identities }: { identities: ContactIdentity[] }) {
  if (identities.length === 0) return <p className={styles.muted}>No email address or phone number on this contact.</p>;
  return (
    <dl className={styles.pairs}>
      {identities.map((identity) => (
        <div key={`${identity.kind}:${identity.value}`} className={styles.pair}>
          <dt>{IDENTITY_KIND[identity.kind]}</dt>
          <dd>
            <span className={styles.value}>{identity.value}</span>
            <span className={styles.muted}>{IDENTITY_VERIFIER[identity.verified_by]}</span>
          </dd>
        </div>
      ))}
    </dl>
  );
}

export function CustomFieldList({ fields }: { fields: CustomFields }) {
  const entries = Object.entries(fields);
  if (entries.length === 0) return <p className={styles.muted}>No custom fields.</p>;
  return (
    <dl className={styles.pairs}>
      {entries.map(([name, value]) => (
        <div key={name} className={styles.pair}>
          <dt>{name}</dt>
          <dd className={styles.value}>{displayValue(value)}</dd>
        </div>
      ))}
    </dl>
  );
}

export function ConversationHistory({ conversations }: { conversations: ContactConversation[] }) {
  const path = useWorkspacePath();
  if (conversations.length === 0) return <p className={styles.muted}>No conversations are linked to this contact.</p>;
  return (
    <ul className={styles.history}>
      {conversations.map((conversation) => (
        <li key={conversation.id}>
          <Link className={styles.conversation} to={path("inbox", conversation.id)}>
            <span className={styles.conversationTitle}>{conversation.subject || conversation.preview || "Conversation"}</span>
            <span className={styles.conversationMeta}>
              <Badge tone={STATUS[conversation.status].tone}>{STATUS[conversation.status].label}</Badge>
              <span>{CHANNEL[conversation.channel]}</span>
              {conversation.last_message_at ? <span>{dateTime(conversation.last_message_at)}</span> : null}
            </span>
            {conversation.preview && conversation.subject ? <span className={styles.preview}>{conversation.preview}</span> : null}
          </Link>
        </li>
      ))}
    </ul>
  );
}
