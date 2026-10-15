import { useEffect, useId, useRef, useState, type Dispatch, type SubmitEvent, type KeyboardEvent } from "react";
import { Send } from "lucide-react";
import { ApiError } from "@/shared/api/client";
import { Button } from "@/shared/ui/Button";
import { TextAreaField } from "@/shared/ui/Field";
import { FormError } from "@/shared/ui/FormError";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { ConversationDetail, DeliveryResponse } from "../api";
import { channelLabels } from "../labels";
import { useSendReply } from "../queries";
import { AttachmentStager } from "./AttachmentStager";
import { buildReplyRequest, composerProblem, type ComposerAction, type ComposerState } from "./composerState";
import { EmailReplyFields } from "./EmailReplyFields";
import { attemptFor, type ReplyAttempt } from "./replyAttempt";
import { WhatsAppTemplateFields } from "./WhatsAppTemplateFields";
import styles from "./Composer.module.css";

interface ComposerProps {
  conversation: Pick<ConversationDetail, "id" | "channel" | "subject" | "account_id" | "whatsapp_service_window_open">;
  state: ComposerState;
  dispatch: Dispatch<ComposerAction>;
  /** Called when the server accepted the send but flagged something to check (HTTP 202). */
  onWarning: (response: DeliveryResponse) => void;
}

/** Writes and sends a reply through the conversation's own channel account. */
export function Composer({ conversation, state, dispatch, onWarning }: ComposerProps) {
  const send = useSendReply(conversation.id);
  const toast = useToast();
  const headingId = useId();
  const [problem, setProblem] = useState<string | null>(null);
  const bodyRef = useRef<HTMLTextAreaElement>(null);
  const attempt = useRef<ReplyAttempt | null>(null);
  const isEmail = conversation.channel === "email";
  const whatsappWindowClosed = conversation.channel === "whatsapp" && !conversation.whatsapp_service_window_open;
  const templateRequired = whatsappWindowClosed && !state.template;

  // Loading an assistant draft moves focus to the message so it can be reviewed and edited.
  useEffect(() => {
    if (!state.draftId) return;
    bodyRef.current?.focus();
  }, [state.draftId]);

  function submit(event?: SubmitEvent) {
    event?.preventDefault();
    if (send.isPending) return;
    if (templateRequired) {
      setProblem("This customer’s 24-hour window has closed. Select a Meta-approved template to send a message, or wait for the customer to message again.");
      return;
    }
    const issue = composerProblem(state);
    setProblem(issue);
    if (issue) return;
    const content = buildReplyRequest(state, conversation.channel);
    const current = attemptFor(attempt.current, conversation.id, content, () => crypto.randomUUID());
    attempt.current = current;
    send.mutate({ ...content, client_request_id: current.requestId }, {
      onError: (cause) => {
        // The server answered, so this attempt is settled; sending again is a new reply.
        // Without an answer the outcome is unknown and an identical retry must reuse the id.
        if (cause instanceof ApiError) attempt.current = null;
      },
      onSuccess: (response) => {
        attempt.current = null;
        dispatch({ type: "sent" });
        if (response.warning) onWarning(response);
        else toast.success(state.template ? "Template sent" : conversation.channel === "website" ? "Reply submitted for visitor" : "Reply sent");
      },
    });
  }

  function sendOnShortcut(event: KeyboardEvent) {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      submit();
    }
  }

  const error = problem ?? (send.error ? errorText(send.error) : null);
  return (
    <form className={styles.composer} aria-labelledby={headingId} onSubmit={submit} noValidate>
      <h3 id={headingId} className="visually-hidden">
        Reply by {channelLabels[conversation.channel]}
      </h3>
      {isEmail ? <EmailReplyFields state={state} dispatch={dispatch} conversationSubject={conversation.subject} /> : null}
      {conversation.channel === "whatsapp" ? <WhatsAppTemplateFields state={state} dispatch={dispatch} accountId={conversation.account_id} freeTextAllowed={!whatsappWindowClosed} /> : null}
      {whatsappWindowClosed ? (
        <p className={styles.windowNotice} role="status">
          This customer’s 24-hour window has closed. Select a Meta-approved template to send a message, or wait for the customer to message again.
        </p>
      ) : null}
      {state.template || whatsappWindowClosed ? null : (
        <TextAreaField
          ref={bodyRef}
          label="Message"
          rows={3}
          value={state.body}
          placeholder="Write a reply…"
          hint={state.draftId ? "Started from an assistant draft. Your edits are what gets sent." : undefined}
          onKeyDown={sendOnShortcut}
          onChange={(event) => {
            dispatch({ type: "setBody", body: event.target.value });
            setProblem(null);
          }}
        />
      )}
      {error ? (
        <FormError>
          {error}
        </FormError>
      ) : null}
      <div className={styles.footer}>
        <div className={styles.footerStart}>
          {isEmail ? <AttachmentStager conversationId={conversation.id} attachments={state.attachments} dispatch={dispatch} /> : null}
          <p className={styles.note}>Ctrl/⌘ + Enter sends</p>
        </div>
        <Button type="submit" variant="primary" icon={<Send size={15} aria-hidden />} pending={send.isPending} disabled={templateRequired}>
          {state.template ? "Send template" : templateRequired ? "Template required" : "Send reply"}
        </Button>
      </div>
    </form>
  );
}
