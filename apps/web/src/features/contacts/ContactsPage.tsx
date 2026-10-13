import { useState } from "react";
import { useNavigate } from "react-router";
import { UserPlus } from "lucide-react";
import { SavedViewsBar } from "@/features/saved-views/SavedViewsBar";
import { Button } from "@/shared/ui/Button";
import { Page } from "@/shared/ui/Page";
import { useContacts, type ContactDetail } from "./api";
import { ContactDialog } from "./ContactDialog";
import { ContactDirectory } from "./ContactDirectory";
import { ContactProfile, NoContactSelected } from "./ContactProfile";
import { queryToView } from "./contactsParams";
import { useContactsParams } from "./useContactsParams";
import styles from "./ContactsPage.module.css";

/** Which contact dialog is open: none, a new contact, or an existing one. */
type Editing = { contact: ContactDetail | null } | null;

export function ContactsPage() {
  const params = useContactsParams();
  const navigate = useNavigate();
  const contacts = useContacts(params.query);
  const [editing, setEditing] = useState<Editing>(null);
  const canManage = contacts.data?.can_manage ?? false;
  const hasContacts = (contacts.data?.items.length ?? 0) > 0;
  const startAdd = canManage ? () => { setEditing({ contact: null }); } : null;

  return (
    <Page
      title="Contacts"
      description="The people and companies your team works with: contact methods, tags, notes and custom fields."
      actions={
        startAdd ? (
          <Button variant="primary" icon={<UserPlus size={16} aria-hidden />} onClick={startAdd}>
            Add contact
          </Button>
        ) : null
      }
    >
      <SavedViewsBar
        scope="contacts"
        filters={queryToView(params.query)}
        isActive={(view) => view.id === params.viewId}
        summary="the current contact search"
        onApply={params.applyView}
        onSaved={params.markViewSaved}
        onDeleted={() => {
          params.applyView(null);
        }}
      />
      <div className={styles.workspace}>
        <ContactDirectory query={params.query} selectedId={params.contactId} contactHref={params.contactHref} onQueryChange={params.setQuery} onAdd={startAdd} />
        {params.contactId ? (
          <ContactProfile
            key={params.contactId}
            contactId={params.contactId}
            directoryHref={params.contactHref("")}
            onEdit={(contact) => { setEditing({ contact }); }}
          />
        ) : hasContacts ? (
          <NoContactSelected />
        ) : null}
      </div>
      {editing ? (
        <ContactDialog
          key={editing.contact?.id ?? "new"}
          contact={editing.contact}
          onClose={() => { setEditing(null); }}
          onCreated={(id) => {
            setEditing(null);
            void navigate(params.contactHref(id));
          }}
        />
      ) : null}
    </Page>
  );
}
