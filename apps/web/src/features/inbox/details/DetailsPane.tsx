import { useId, useState } from "react";
import { Link } from "react-router";
import { AlertTriangle, X } from "lucide-react";
import { useWorkspacePath } from "@/features/session/workspace";
import { Button, IconButton } from "@/shared/ui/Button";
import { dateTime, initials } from "@/shared/lib/format";
import type { ConversationDetail } from "../api";
import { channelLabels } from "../labels";
import { AiDraftsControl } from "./AiDraftsControl";
import { AssigneeSelect } from "./AssigneeSelect";
import { conversationContact } from "./contact";
import { EscalateDialog } from "./EscalateDialog";
import styles from "./DetailsPane.module.css";

interface DetailsPaneProps {
  id: string;
  conversation: ConversationDetail;
  open: boolean;
  onClose: () => void;
}

/** The right column: who the customer is, who owns the conversation, escalation and assistant controls. */
export function DetailsPane({ id, conversation, open, onClose }: DetailsPaneProps) {
  const [escalating, setEscalating] = useState(false);
  const headingId = useId();
  const path = useWorkspacePath();
  const contact = conversationContact(conversation.messages);
  const linked = conversation.contact;
  const contactName = linked?.display_name || contact?.name;
  const lastMessage = conversation.messages.at(-1);

  return (
    <aside id={id} className={styles.pane} data-open={open || undefined} aria-labelledby={headingId}>
      <header className={styles.top}>
        <h2 id={headingId} className={styles.heading}>
          Details
        </h2>
        <IconButton label="Close details" className={styles.close} onClick={onClose}>
          <X size={16} aria-hidden />
        </IconButton>
      </header>

      <section className={styles.contact} aria-label="Contact">
        <span className={styles.avatar} aria-hidden>
          {initials(contactName ?? "")}
        </span>
        <p className={styles.contactName}>{contactName ?? "Unknown contact"}</p>
        {linked?.company ? <p className={styles.muted}>{linked.company}</p> : null}
        <p className={styles.muted}>{contact?.address || "No address on these messages"}</p>
        {linked ? <Link to={path("contacts", linked.id)}>View contact</Link> : null}
      </section>

      <section className={styles.block}>
        <h3 className={styles.label}>Conversation</h3>
        <dl className={styles.facts}>
          <dt>Channel</dt>
          <dd>{channelLabels[conversation.channel]}</dd>
          <dt>Messages</dt>
          <dd>{conversation.messages.length}</dd>
          <dt>Last message</dt>
          <dd>{lastMessage ? dateTime(lastMessage.sent_at) : "None yet"}</dd>
        </dl>
        <AssigneeSelect conversation={conversation} />
      </section>

      <section className={styles.block}>
        <h3 className={styles.label}>Escalation</h3>
        <EscalationSummary conversation={conversation} />
        <Button
          size="sm"
          icon={<AlertTriangle size={15} aria-hidden />}
          onClick={() => {
            setEscalating(true);
          }}
        >
          Escalate to a person
        </Button>
        <EscalateDialog
          conversationId={conversation.id}
          open={escalating}
          onClose={() => {
            setEscalating(false);
          }}
        />
      </section>

      <section className={styles.block}>
        <h3 className={styles.label}>Assistant</h3>
        <AiDraftsControl conversation={conversation} />
      </section>
    </aside>
  );
}

type EscalationSummaryProps = { conversation: Pick<ConversationDetail, "status" | "escalation_reason" | "escalation_due_at"> };

/** The latest escalation. Its deadline only matters while the conversation is still being worked. */
function EscalationSummary({ conversation }: EscalationSummaryProps) {
  if (!conversation.escalation_reason) return <p className={styles.muted}>Not escalated.</p>;
  const closed = conversation.status === "resolved" || conversation.status === "archived";
  const due = closed ? null : conversation.escalation_due_at;
  const overdue = due !== null && isPast(due);
  return (
    <div className={styles.escalation}>
      <p>{conversation.escalation_reason}</p>
      {due ? (
        <p className={overdue ? styles.overdue : styles.muted}>
          {overdue ? "Response overdue since" : "Respond by"} <time dateTime={due}>{dateTime(due)}</time>
        </p>
      ) : null}
    </div>
  );
}

function isPast(iso: string): boolean {
  return new Date(iso).getTime() <= Date.now();
}
