import { useId, useMemo, useState, type SyntheticEvent } from "react";
import { Link } from "react-router";
import { ArrowRight, BookOpenCheck, HelpCircle, Inbox, MailCheck, ShieldCheck, UserRoundCheck } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { PageHeader } from "@/shared/ui/page-header";
import { Textarea } from "@/shared/ui/textarea";
import { ErrorState } from "@/shared/ui/error-state";
import { canManage } from "@/features/session/api";
import { useWorkspace } from "@/features/session/workspace";
import { validateDirection, type EmailDraft, type EmailFieldErrors } from "@/features/channels/emailForm";
import { getEmailProviderPreset, inferEmailProvider } from "@/features/channels/emailProviderGuide";
import { ConnectionErrorMessage } from "@/features/channels/ConnectionErrorMessage";
import { SETUP_STEPS } from "./setup";
import { EMAIL_AUTORESPONDER } from "./starter";
import { buildSetupRequest } from "./request";
import { SetupProgressPanel } from "./SetupProgressPanel";
import { useAutoReplySetup } from "./useAutoReplySetup";

/** What the Agent does with each email, stated plainly before anything is switched on. */
const OUTCOMES = [
  { icon: BookOpenCheck, title: "Answers from your approved knowledge", body: "If your knowledge covers the question, the customer gets an answer in the agent's own words, quoting the entry it came from." },
  { icon: HelpCircle, title: "Asks for one missing detail", body: "When the answer depends on something the customer left out, it asks for just that." },
  { icon: UserRoundCheck, title: "Hands everything else to your team", body: "No guessing. The customer is told a teammate will follow up, and the email waits in your inbox." },
] as const;

export function AutoReplySetupPage() {
  const { role } = useWorkspace();
  if (!canManage(role)) {
    return <main className="mx-auto w-full max-w-3xl p-6"><ErrorState error={new Error("Only account admins and owners can turn on automatic replies.")} /></main>;
  }
  return <SetupForm />;
}

function SetupForm() {
  const ids = { address: useId(), password: useId(), instructions: useId(), handoff: useId(), inboxServer: useId(), outboxServer: useId() };
  const setup = useAutoReplySetup();
  const [address, setAddress] = useState("");
  const [password, setPassword] = useState("");
  const [inboxServer, setInboxServer] = useState("");
  const [outboxServer, setOutboxServer] = useState("");
  const [instructions, setInstructions] = useState(EMAIL_AUTORESPONDER.instructions);
  const [handoff, setHandoff] = useState(EMAIL_AUTORESPONDER.handoff_message);
  const [errors, setErrors] = useState<EmailFieldErrors>({});

  const provider = useMemo(() => inferEmailProvider(address), [address]);
  const preset = getEmailProviderPreset(provider);
  const inbox = inboxServer || preset?.inboxHost || "";
  const outbox = outboxServer || preset?.outboxHost || "";
  const needsServers = !preset;
  const running = setup.status === "running";

  const draft = (): EmailDraft => ({
    address, name: "",
    inbox: { server: inbox, port: String(preset?.inboxPort ?? 993), username: "", password },
    outbox: { server: outbox, port: String(preset?.outboxPort ?? 587), username: "", password },
  });

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const current = draft();
    const found = { ...validateDirection(current, "inbox", true), ...validateDirection(current, "outbox", true) };
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    void setup.start(buildSetupRequest(current, { ...EMAIL_AUTORESPONDER, instructions, handoff_message: handoff }));
  };

  if (setup.status === "done") return <Done address={address.trim()} />;

  return (
    <main className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title="Reply to every email automatically" description="Connect a mailbox and Inquiry answers new customer email for you. Anything it cannot answer safely goes to your team." />
      <form onSubmit={submit} noValidate className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="grid gap-6">
          <Card>
            <CardHeader><CardTitle className="text-base">1. Your mailbox</CardTitle><CardDescription>The address customers write to. Replies are sent from it.</CardDescription></CardHeader>
            <CardContent className="grid gap-4">
              <div className="grid gap-1.5">
                <Label htmlFor={ids.address}>Email address</Label>
                <Input id={ids.address} type="email" autoComplete="email" placeholder="support@yourcompany.com" value={address} onChange={(e) => { setAddress(e.target.value); }} aria-invalid={Boolean(errors.address)} aria-describedby={`${ids.address}-note`} disabled={running} />
                <p id={`${ids.address}-note`} className={errors.address ? "text-xs text-destructive" : "text-xs text-muted-foreground"} role={errors.address ? "alert" : undefined}>
                  {errors.address ?? (preset ? `${preset.label} detected. Mail server settings are filled in for you.` : "We fill in the mail server for Gmail, Microsoft 365, Yahoo, iCloud and Zoho.")}
                </p>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor={ids.password}>App password</Label>
                <Input id={ids.password} type="password" autoComplete="off" value={password} onChange={(e) => { setPassword(e.target.value); }} aria-invalid={Boolean(errors.password)} aria-describedby={`${ids.password}-note`} disabled={running} />
                <p id={`${ids.password}-note`} className={errors.password ? "text-xs text-destructive" : "text-xs text-muted-foreground"} role={errors.password ? "alert" : undefined}>
                  {errors.password ?? "Create it in your email provider's security settings; your normal password will not work. Stored encrypted and never shown again."}
                </p>
              </div>
              {needsServers ? (
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <ServerField id={ids.inboxServer} label="Incoming server (IMAP)" placeholder="imap.example.com" value={inboxServer} error={errors.server} onChange={setInboxServer} disabled={running} />
                  <ServerField id={ids.outboxServer} label="Outgoing server (SMTP)" placeholder="smtp.example.com" value={outboxServer} onChange={setOutboxServer} disabled={running} />
                </div>
              ) : null}
            </CardContent>
          </Card>
          <Card>
            <CardHeader><CardTitle className="text-base">2. What the Agent does</CardTitle><CardDescription>Every new email gets one of these. You can change the wording below.</CardDescription></CardHeader>
            <CardContent className="grid gap-5">
              <ul className="grid gap-3">
                {OUTCOMES.map(({ icon: Icon, title, body }) => (
                  <li key={title} className="flex items-start gap-3"><span className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-md bg-ai-muted text-ai-muted-foreground"><Icon size={16} aria-hidden /></span><div className="grid gap-0.5"><p className="text-sm font-medium">{title}</p><p className="text-sm text-muted-foreground">{body}</p></div></li>
                ))}
              </ul>
              <details className="group rounded-lg border border-border">
                <summary className="cursor-pointer select-none rounded-lg px-4 py-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">Edit the Agent's instructions</summary>
                <div className="grid gap-4 border-t border-border p-4">
                  <div className="grid gap-1.5"><Label htmlFor={ids.instructions}>Instructions</Label><Textarea id={ids.instructions} className="min-h-56 font-mono text-xs" value={instructions} onChange={(e) => { setInstructions(e.target.value); }} disabled={running} /></div>
                  <div className="grid gap-1.5"><Label htmlFor={ids.handoff}>Message when a teammate will follow up</Label><Input id={ids.handoff} value={handoff} onChange={(e) => { setHandoff(e.target.value); }} disabled={running} /><p className="text-xs text-muted-foreground">Sent word for word, so keep it short and free of promises.</p></div>
                </div>
              </details>
              <p className="flex items-start gap-2 text-sm text-muted-foreground"><ShieldCheck size={16} className="mt-0.5 shrink-0" aria-hidden />Only email that arrives after you connect is answered. Older mail is kept as history and never replied to.</p>
            </CardContent>
          </Card>
        </div>
        <Card className="lg:sticky lg:top-6">
          <CardHeader><CardTitle className="text-base">3. Turn it on</CardTitle><CardDescription>{SETUP_STEPS.length} checks run in order. If one fails, fix it and press the button again; nothing is created twice.</CardDescription></CardHeader>
          <CardContent className="grid gap-4">
            <SetupProgressPanel steps={setup.steps} />
            {setup.failure ? <ConnectionErrorMessage message={setup.failure.message} /> : null}
            <Button type="submit" disabled={running} aria-busy={running} className="w-full">{running ? "Setting up…" : setup.failure ? "Try again" : "Turn on automatic replies"}</Button>
          </CardContent>
        </Card>
      </form>
    </main>
  );
}

function ServerField({ id, label, value, onChange, placeholder, error, disabled }: { id: string; label: string; value: string; onChange: (value: string) => void; placeholder: string; error?: string; disabled?: boolean }) {
  return <div className="grid gap-1.5"><Label htmlFor={id}>{label}</Label><Input id={id} value={value} placeholder={placeholder} onChange={(e) => { onChange(e.target.value); }} aria-invalid={Boolean(error)} disabled={disabled} />{error ? <p className="text-xs text-destructive" role="alert">{error}</p> : null}</div>;
}

function Done({ address }: { address: string }) {
  return (
    <main className="mx-auto grid w-full max-w-3xl content-start gap-6 p-6 max-sm:p-4">
      <PageHeader title="Automatic replies are on" description={`Inquiry now watches ${address} and answers new email as it arrives.`} />
      <Alert><MailCheck size={18} aria-hidden /><div><AlertTitle>Try it now</AlertTitle><AlertDescription>Send an email to {address} from another address. Checking happens about every 45 seconds, so the reply should arrive within a minute or two.</AlertDescription></div></Alert>
      <Card><CardContent className="grid gap-1 p-2">
        <NextLink to="/app/assistant/knowledge" icon={BookOpenCheck} title="Write the answers it can give" body="Every fact in a reply must quote an approved entry. Add your common questions so more replies can be sent." />
        <NextLink to="/app/inbox" icon={Inbox} title="Watch the inbox" body="Every reply, and every email waiting for a teammate, shows up here." />
      </CardContent></Card>
    </main>
  );
}

function NextLink({ to, icon: Icon, title, body }: { to: string; icon: typeof Inbox; title: string; body: string }) {
  return <Link to={to} className="flex items-center gap-3 rounded-md p-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring"><Icon size={18} className="shrink-0" aria-hidden /><span className="grid flex-1 gap-0.5"><span className="text-sm font-medium">{title}</span><span className="text-sm text-muted-foreground">{body}</span></span><ArrowRight size={16} aria-hidden /></Link>;
}
