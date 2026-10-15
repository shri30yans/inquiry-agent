import { useId, useState, type SyntheticEvent } from "react";
import { Badge } from "@/shared/ui/Badge";
import { Button } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { TextAreaField, TextField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { Channel } from "./api";
import { useSaveWebsiteChannel } from "./api";
import { accountStatusLabel, channelTitle } from "./status";
import { toWebsiteInput, validateWebsiteDraft, websiteDraftFrom, type WebsiteFieldErrors } from "./websiteForm";
import styles from "./ChannelDialog.module.css";

interface WebsiteChannelDialogProps {
  channel: Channel | undefined;
  onClose: () => void;
  onSaved: (id: string) => void;
}

export function WebsiteChannelDialog({ channel, onClose, onSaved }: WebsiteChannelDialogProps) {
  const formId = useId();
  const toast = useToast();
  const save = useSaveWebsiteChannel((id) => {
    onSaved(id);
    toast.success(channel ? "Website API settings saved" : "Website API created");
  });
  const [draft, setDraft] = useState(() => websiteDraftFrom(channel));
  const [errors, setErrors] = useState<WebsiteFieldErrors>({});
  const [failure, setFailure] = useState<string>();
  const update = (values: Partial<typeof draft>) => {
    setDraft((current) => ({ ...current, ...values }));
  };

  function submit(event: SyntheticEvent) {
    event.preventDefault();
    const nextErrors = validateWebsiteDraft(draft);
    setErrors(nextErrors);
    if (Object.keys(nextErrors).length) return;
    setFailure(undefined);
    save.mutate({ accountId: channel?.id, input: toWebsiteInput(draft) }, {
      onError: (error) => {
        setFailure(errorText(error));
      },
    });
  }

  const status = channel ? accountStatusLabel(channel.status) : undefined;
  const publicBase = `${window.location.origin}/public/v1`;

  return (
    <Dialog
      open
      width="lg"
      title={channel ? `Website API: ${channelTitle(channel)}` : "Add website API"}
      description="Expose the public website messaging API for a site you control. No hosted chat widget is included."
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Close</Button>
          <Button type="submit" form={formId} variant="primary" pending={save.isPending}>
            Save website API
          </Button>
        </>
      }
    >
      {status ? <p>Status: <Badge tone={status.tone}>{channel?.status === "active" ? "Available" : status.label}</Badge></p> : null}
      <form id={formId} className={styles.columns} onSubmit={submit} noValidate>
        <TextField
          label="Display name"
          value={draft.name}
          onChange={(event) => {
            update({ name: event.target.value });
          }}
          error={errors.name}
          hint="A label for your team, for example Customer support."
          maxLength={140}
          required
        />
        <TextAreaField
          label="Allowed website origins"
          value={draft.allowedOrigins}
          onChange={(event) => {
            update({ allowedOrigins: event.target.value });
          }}
          error={errors.allowedOrigins}
          hint="Enter one bare HTTPS origin per line. HTTP is allowed for localhost during development. No paths or wildcards."
          placeholder="https://www.example.com"
          rows={4}
          required
        />
      </form>
      {failure ? <p role="alert" className="text-sm text-destructive">{failure}</p> : null}
      {channel ? (
        <div className={styles.guidance}>
          <p><strong>Public channel ID</strong><br /><code>{channel.id}</code></p>
          <p>Base URL: <code>{publicBase}</code>. This uses the current app host; if your Inquiry API runs on a separate host, replace this host with the API origin.</p>
          <ol>
            <li>Create one visitor session with <code>POST {publicBase}/websites/{channel.id}/sessions</code>, the visitor site’s <code>Origin</code> header, and JSON body <code>{"{}"}</code>.</li>
            <li>Keep the returned visitor token in that visitor’s browser session. It is scoped to the visitor and expires at the returned <code>expires_at</code>.</li>
            <li>Read messages with <code>GET {publicBase}/websites/{channel.id}/messages</code> and send text with <code>POST {publicBase}/websites/{channel.id}/messages</code>. Include the same <code>Origin</code> and <code>Authorization: Bearer &lt;visitor token&gt;</code> headers.</li>
            <li>End a visitor session with <code>DELETE {publicBase}/websites/{channel.id}/session</code>, using the same visitor token and origin.</li>
          </ol>
          <p>The session response includes <code>session_id</code>, <code>token</code>, <code>expires_at</code>, and <code>conversation_id</code>. Send messages as <code>{'{"client_request_id":"…","body":"…"}'}</code>. Message reads return <code>messages</code> and <code>next_cursor</code>; pass <code>?before=&lt;next_cursor&gt;</code> on the next GET to page older messages. Pages default to 50 messages, up to 100. Replies sent by your team appear in the visitor message list.</p>
        </div>
      ) : (
        <div className={styles.guidance}>
          <p>After saving, this page will show the public channel ID and session/message endpoints for integration.</p>
          <p>Only the origins listed above can use browser requests to this channel. The server validates origins and applies CORS checks.</p>
        </div>
      )}
    </Dialog>
  );
}
