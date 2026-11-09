import { useState } from "react";
import { Check, Copy, Paintbrush } from "lucide-react";
import { Link, useParams } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { PageHeader } from "@/shared/ui/page-header";
import { toast } from "sonner";
import { useChannels, useWebsiteDiagnostics, useRotateWebsiteIdentitySecret } from "./api";
import type { Channel } from "@/shared/api/channelTypes";
import { ChannelNavigation } from "./ChannelNavigation";

export function WebsiteInstallationPage() {
  const { channelId } = useParams();
  const channels = useChannels();
  const path = useAccountPath();
  if (channels.isPending)
    return (
      <main className="grid gap-6 p-6"><PageHeader title="Install website chat" />
        <LoadingState label="Loading website channel" />
      </main>
    );
  if (channels.isError)
    return (
      <main className="grid gap-6 p-6"><PageHeader title="Install website chat" />
        <ErrorState
          error={channels.error}
          onRetry={() => void channels.refetch()}
        />
      </main>
    );
  const channel = channels.data.find(
    (item) => item.id === channelId && item.channel === "website",
  );
  if (!channel)
    return (
      <main className="grid gap-6 p-6"><PageHeader title="Install website chat" />
        <EmptyState
          title="Website channel not found"
          description="Choose a website channel from Channels."
          action={<Button asChild variant="outline"><Link to={path("channels")}>All channels</Link></Button>}
        />
      </main>
    );
  return (
    <main className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title={`Install ${channel.name}`} description="Install the hosted widget or connect a custom interface with the public visitor API." actions={<Button asChild variant="outline"><Link to={path("channels")}>← All channels</Link></Button>} />
      <ChannelNavigation channel={channel} />
      <Card><CardHeader><CardTitle>Website installation</CardTitle><CardDescription>Widget deployment, signed identity, and API diagnostics.</CardDescription></CardHeader>
        <CardContent>
          <InstallGuide channel={channel} />
        </CardContent>
      </Card>
    </main>
  );
}
function InstallGuide({ channel }: { channel: Channel }) {
  const path = useAccountPath();
  const [copied, setCopied] = useState<string>();
  const diagnostics=useWebsiteDiagnostics(channel.id);
  const rotateSecret=useRotateWebsiteIdentitySecret(channel.id);
  const [identitySecret,setIdentitySecret]=useState<string>();
  const apiOrigin = (
    import.meta.env.VITE_INQUIRY_API_ORIGIN || window.location.origin
  ).replace(/\/+$/, "");
  const publicBase = `${apiOrigin}/public/v1`;
  const embedCode = `<script async src="${apiOrigin}/public/widget/v1.js" data-channel-id="${channel.id}"></script>`;
  const base = `${publicBase}/websites/${channel.id}`;
  const sessionCode = curlLines(
    `curl -X POST '${base}/sessions'`,
    "-H 'Origin: https://shop.example.com'",
    "-H 'Content-Type: application/json'",
    "-d '{}'",
  );
  const sendCode = curlLines(
    `curl -X POST '${base}/messages'`,
    "-H 'Origin: https://shop.example.com'",
    "-H 'Authorization: Bearer <visitor-token>'",
    "-H 'Content-Type: application/json'",
    `-d '{"client_request_id":"<uuid>","body":"Hello, I need help."}'`,
  );
  const readCode = curlLines(
    `curl '${base}/messages?limit=50'`,
    "-H 'Origin: https://shop.example.com'",
    "-H 'Authorization: Bearer <visitor-token>'",
  );
  const deleteCode = curlLines(
    `curl -X DELETE '${base}/session'`,
    "-H 'Origin: https://shop.example.com'",
    "-H 'Authorization: Bearer <visitor-token>'",
  );
  const identityCode = identitySecret
    ? [
        "import { createHmac, randomUUID } from 'node:crypto';",
        "const secret = process.env.INQUIRY_WIDGET_SECRET;",
        `const assertion = Buffer.from(JSON.stringify({ channel_id: "${channel.id}", external_user_id: user.id, email: user.email, name: user.name, issued_at: Math.floor(Date.now() / 1000), nonce: randomUUID() })).toString("base64url");`,
        'const signature = createHmac("sha256", secret).update(assertion).digest("hex");',
        `await fetch("${base}/identity", { method: "POST", headers: { Authorization: \`Bearer \${visitorToken}\`, Origin: "https://shop.example.com", "Content-Type": "application/json" }, body: JSON.stringify({ assertion, signature }) });`,
      ].join("\n")
    : "";

  function generateIdentitySecret() {
    rotateSecret.mutate(undefined, {
      onSuccess: (result) => {
        setIdentitySecret(result.secret);
        toast.success("New identity secret generated. Copy it now; it will not be shown again.");
      },
      onError: (error) => {
        toast.error(error.message);
      },
    });
  }

  async function copyCode(key: string, value: string) {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(key);
      toast.success("Copied to clipboard.");
    } catch {
      toast.error("Could not copy code. Select and copy it manually.");
    }
  }

  return (
    <div className="mt-4 grid gap-6">
      <section className="grid min-w-0 gap-3 border-t border-border pt-5" aria-labelledby="website-identity-title">
        <h3 id="website-identity-title">Identity verification</h3>
        <p>Let your server prove a signed-in visitor&apos;s identity. Keep the secret on your server and send only the short-lived signed assertion through the visitor API.</p>
        <Button variant="secondary" disabled={rotateSecret.isPending} aria-busy={rotateSecret.isPending} onClick={generateIdentitySecret}>
          {identitySecret ? "Rotate secret" : "Generate secret"}
        </Button>
        {rotateSecret.isError && <p role="alert">Could not generate an identity secret. Try again.</p>}
        {identitySecret && <>
          <CodeExample code={identitySecret} label="Identity secret — shown once" copied={copied==="identity-secret"} onCopy={()=>{void copyCode("identity-secret",identitySecret);}} />
          <p className="text-xs leading-relaxed text-muted-foreground">Store this value in your server&apos;s secret manager. Rotating it immediately invalidates assertions signed with the previous secret.</p>
          <CodeExample code={identityCode} label="Server assertion example" copied={copied==="identity-example"} onCopy={()=>{void copyCode("identity-example",identityCode);}} />
        </>}
      </section>
      <section className="grid min-w-0 gap-3 border-t border-border pt-5" aria-labelledby="website-diagnostics-title">
        <h3 id="website-diagnostics-title">Diagnostics</h3>
        {diagnostics.isPending && <p role="status">Loading widget diagnostics…</p>}
        {diagnostics.isError && <div role="alert"><p>Could not load widget diagnostics.</p><Button variant="outline" size="sm" onClick={()=>void diagnostics.refetch()}>Retry</Button></div>}
        {diagnostics.isSuccess && !diagnostics.data.last_seen_at && <p>No visitor has loaded the widget yet.</p>}
        {diagnostics.isSuccess && diagnostics.data.last_seen_at && <p>Last seen from origin {diagnostics.data.last_seen_origin} at {new Date(diagnostics.data.last_seen_at).toLocaleString()}.</p>}
        {diagnostics.isSuccess && <p>Origin mismatch rejections: {diagnostics.data.origin_rejections}</p>}
      </section>
      <section className="grid min-w-0 gap-3 border-t border-border pt-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="grid gap-1">
            <h3>Install the hosted chat</h3>
            <p>
              Paste this snippet before the closing <code>&lt;/body&gt;</code>{" "}
              tag on an allowed website.
            </p>
          </div>
          <Button asChild size="sm" variant="outline">
            <Link to={path("channels", channel.id, "widget")}>
              <Paintbrush size={14} aria-hidden />
              Edit widget
            </Link>
          </Button>
        </div>
        <CodeExample
          code={embedCode}
          label="Widget embed"
          copied={copied === "embed"}
          onCopy={() => {
            void copyCode("embed", embedCode);
          }}
        />
        <p className="text-xs leading-relaxed text-muted-foreground">
          The script loads the saved appearance and securely sends visitor
          messages to this channel. Add allowed website origins in the channel
          connection settings, then install the snippet. Visitor messages appear
          in your Inbox.
        </p>
      </section>

      <section className="grid min-w-0 gap-3 border-t border-border pt-5">
        <h3>Build a custom integration</h3>
        <p>
          Use the public API when you want to build your own chat interface.
          These examples use <code>curl</code>; browser requests send the
          page&apos;s <code>Origin</code> header automatically.
        </p>
        <p className="break-words">
          API base <code>{base}</code>
        </p>
        <CodeExample
          code={sessionCode}
          label="1. Create a visitor session"
          copied={copied === "session"}
          onCopy={() => {
            void copyCode("session", sessionCode);
          }}
        />
        <p className="text-xs leading-relaxed text-muted-foreground">
          Store the returned <code>resume_credential</code> securely in the
          visitor&apos;s browser and send it in the next session request. The
          short-lived access <code>token</code> expires at <code>expires_at</code>.
        </p>
        <CodeExample
          code={sendCode}
          label="2. Send a visitor message"
          copied={copied === "send"}
          onCopy={() => {
            void copyCode("send", sendCode);
          }}
        />
        <CodeExample
          code={readCode}
          label="3. Read visitor-visible messages"
          copied={copied === "read"}
          onCopy={() => {
            void copyCode("read", readCode);
          }}
        />
        <CodeExample
          code={deleteCode}
          label="4. End the visitor session"
          copied={copied === "delete"}
          onCopy={() => {
            void copyCode("delete", deleteCode);
          }}
        />
        <p className="text-xs leading-relaxed text-muted-foreground">
          Generate a new UUID for each message and reuse it only for retries.
          The API returns published team replies; it does not expose drafts or
          internal notes. Full response shapes, pagination, errors and limits
          are documented in <code>docs/website-api.md</code>.
        </p>
      </section>
    </div>
  );
}

function CodeExample({
  code,
  label,
  copied,
  onCopy,
}: {
  code: string;
  label: string;
  copied: boolean;
  onCopy: () => void;
}) {
  return (
    <div className="min-w-0 overflow-hidden rounded-md border border-border bg-muted">
      <div className="flex items-center justify-between gap-3 border-b border-border px-3 py-2 text-sm">
        <strong>{label}</strong>
        <Button
          size="sm"
          variant="ghost"
          onClick={onCopy}
        >
          {copied ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <pre className="max-h-48 overflow-auto p-3 text-xs leading-relaxed text-foreground">
        <code>{code}</code>
      </pre>
    </div>
  );
}

function curlLines(...lines: string[]): string {
  return lines.join(` ${String.fromCharCode(92)}\n  `);
}
