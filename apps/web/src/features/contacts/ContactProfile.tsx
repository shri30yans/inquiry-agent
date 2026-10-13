import type { ReactNode } from "react";
import { Link } from "react-router";
import { Pencil, UserRound } from "lucide-react";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useContact, type ContactDetail } from "./api";
import { contactName } from "./contactForm";
import { ConversationHistory, CustomFieldList, IdentityList, ProfileSection } from "./ProfileSections";
import styles from "./ContactProfile.module.css";

interface ContactProfileProps {
  contactId: string;
  directoryHref: string;
  onEdit: (contact: ContactDetail) => void;
}

/** The selected contact's profile, loaded from the URL segment. */
export function ContactProfile({ contactId, directoryHref, onEdit }: ContactProfileProps) {
  const contact = useContact(contactId);

  if (contact.isPending) return <Frame><LoadingState label="Loading contact" /></Frame>;
  if (contact.isError) {
    const missing = contact.error instanceof ApiError && (contact.error.status === 404 || contact.error.status === 400);
    return (
      <Frame>
        {missing ? (
          <EmptyState title="Contact not found" description="This contact does not exist in this workspace, or the link is incorrect." action={<Link to={directoryHref}>Back to all contacts</Link>} />
        ) : (
          <ErrorState error={contact.error} onRetry={() => void contact.refetch()} />
        )}
      </Frame>
    );
  }

  const detail = contact.data;
  return (
    <Frame label={contactName(detail)}>
      <header className={styles.header}>
        <div>
          <h2 className={styles.name}>{contactName(detail)}</h2>
          <p className={styles.muted}>{detail.display_name && detail.company ? detail.company : detail.display_name ? "Individual" : "Company"}</p>
          {detail.tags.length ? (
            <ul className={styles.tags} aria-label="Tags">
              {detail.tags.map((tag) => (
                <li key={tag} className={styles.tag}>
                  {tag}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
        {detail.can_manage ? (
          <Button icon={<Pencil size={15} aria-hidden />} onClick={() => { onEdit(detail); }}>
            Edit contact
          </Button>
        ) : null}
      </header>
      <ProfileSection title="Contact methods">
        <IdentityList identities={detail.identities} />
      </ProfileSection>
      <ProfileSection title="Notes">
        {detail.notes ? <p className={styles.notes}>{detail.notes}</p> : <p className={styles.muted}>No notes yet.</p>}
      </ProfileSection>
      <ProfileSection title="Custom fields">
        <CustomFieldList fields={detail.custom_fields} />
      </ProfileSection>
      <ProfileSection title="Conversation history">
        <ConversationHistory conversations={detail.conversations} />
      </ProfileSection>
    </Frame>
  );
}

/** Shown in the profile area when no contact is selected. */
export function NoContactSelected() {
  return (
    <Frame>
      <EmptyState icon={<UserRound size={20} aria-hidden />} title="Select a contact" description="Choose someone from the directory to see their contact methods, notes, custom fields and linked conversations." />
    </Frame>
  );
}

function Frame({ label = "Contact profile", children }: { label?: string; children: ReactNode }) {
  return (
    <section className={styles.profile} aria-label={label}>
      {children}
    </section>
  );
}
