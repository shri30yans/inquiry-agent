import { useCallback } from "react";
import { SearchX, Users } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { TextField } from "@/shared/ui/Field";
import { EmptyState, ErrorState, LoadingState } from "@/shared/ui/States";
import { useDraftText } from "@/shared/lib/useDraftText";
import { useContacts } from "./api";
import { ContactRow } from "./ContactRow";
import { MAX_QUERY } from "./contactsParams";
import styles from "./ContactDirectory.module.css";

interface ContactDirectoryProps {
  query: string;
  selectedId: string;
  contactHref: (id: string) => string;
  onQueryChange: (query: string) => void;
  onAdd: (() => void) | null;
}


/** Searchable list of contacts; choosing one opens it as a URL segment. */
export function ContactDirectory({ query, selectedId, contactHref, onQueryChange, onAdd }: ContactDirectoryProps) {
  const contacts = useContacts(query);
  const commit = useCallback((value: string) => { onQueryChange(value); }, [onQueryChange]);
  const [text, setText] = useDraftText(query, commit);
  const items = contacts.data?.items ?? [];

  return (
    <section className={styles.directory} aria-label="Contact directory">
      <div className={styles.search} role="search">
        <TextField
          label="Search contacts"
          type="search"
          value={text}
          maxLength={MAX_QUERY}
          placeholder="Name, company, email, phone or tag"
          onChange={(event) => {
            setText(event.target.value);
          }}
        />
      </div>
      {contacts.isPending ? <LoadingState label="Loading contacts" /> : null}
      {contacts.isError ? <ErrorState error={contacts.error} onRetry={() => void contacts.refetch()} /> : null}
      {contacts.isSuccess && items.length === 0 ? (
        query ? (
          <EmptyState
            icon={<SearchX size={20} aria-hidden />}
            title={`No contacts match “${query}”`}
            description="Search looks at names, companies, email addresses, phone numbers and tags."
            action={<Button onClick={() => { onQueryChange(""); }}>Clear search</Button>}
          />
        ) : (
          <EmptyState
            icon={<Users size={20} aria-hidden />}
            title="No contacts yet"
            description={
              onAdd
                ? "Add the people and companies you work with, including their email or phone, tags and notes. Contacts are added here by hand; incoming messages do not create them."
                : "Workspace admins add contacts here by hand; incoming messages do not create them."
            }
            action={onAdd ? <Button variant="primary" onClick={onAdd}>Add contact</Button> : null}
          />
        )
      ) : null}
      {items.length > 0 ? (
        <>
          <p className={styles.count} aria-live="polite">
            {contacts.data?.has_more ? `Showing ${items.length} contacts` : `${items.length} ${items.length === 1 ? "contact" : "contacts"}`}
          </p>
          <ul className={styles.list}>
            {items.map((contact) => (
              <li key={contact.id}>
                <ContactRow contact={contact} selected={contact.id === selectedId} href={contactHref(contact.id)} />
              </li>
            ))}
          </ul>
          {contacts.hasNextPage ? (
            <Button className={styles.loadMore} pending={contacts.isFetchingNextPage} onClick={() => void contacts.fetchNextPage()}>
              Load more contacts
            </Button>
          ) : null}
        </>
      ) : null}
    </section>
  );
}
