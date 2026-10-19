import type { ReactNode } from "react";
import type { EmailDirection } from "./api";

export type EmailProviderId = "choose" | "gmail" | "google_workspace" | "microsoft" | "yahoo" | "icloud" | "zoho" | "custom";

export interface EmailProviderPreset {
  id: Exclude<EmailProviderId, "choose">;
  label: string;
  inboxHost: string;
  outboxHost: string;
  inboxPort: number;
  outboxPort: number;
}

export const EMAIL_PROVIDER_PRESETS: EmailProviderPreset[] = [
  { id: "gmail", label: "Gmail", inboxHost: "imap.gmail.com", outboxHost: "smtp.gmail.com", inboxPort: 993, outboxPort: 587 },
  { id: "google_workspace", label: "Google Workspace (company email hosted by Google)", inboxHost: "imap.gmail.com", outboxHost: "smtp.gmail.com", inboxPort: 993, outboxPort: 587 },
  { id: "microsoft", label: "Microsoft 365 / Outlook", inboxHost: "outlook.office365.com", outboxHost: "smtp.office365.com", inboxPort: 993, outboxPort: 587 },
  { id: "yahoo", label: "Yahoo Mail", inboxHost: "imap.mail.yahoo.com", outboxHost: "smtp.mail.yahoo.com", inboxPort: 993, outboxPort: 587 },
  { id: "icloud", label: "iCloud Mail", inboxHost: "imap.mail.me.com", outboxHost: "smtp.mail.me.com", inboxPort: 993, outboxPort: 587 },
  { id: "zoho", label: "Zoho Mail", inboxHost: "imap.zoho.com", outboxHost: "smtp.zoho.com", inboxPort: 993, outboxPort: 587 },
  { id: "custom", label: "Other provider / custom mail server", inboxHost: "", outboxHost: "", inboxPort: 993, outboxPort: 587 },
];

const providerById = new Map(EMAIL_PROVIDER_PRESETS.map((provider) => [provider.id, provider]));

export function getEmailProviderPreset(id: EmailProviderId): EmailProviderPreset | undefined {
  return id === "choose" ? undefined : providerById.get(id);
}

export function inferEmailProvider(address: string, inboxHost = "", outboxHost = ""): EmailProviderId {
  const host = `${inboxHost} ${outboxHost}`.toLowerCase();
  if (host.includes("gmail.com")) return "gmail";
  if (host.includes("outlook.") || host.includes("office365.com")) return "microsoft";
  if (host.includes("yahoo.")) return "yahoo";
  if (host.includes("icloud.") || host.includes("mail.me.com")) return "icloud";
  if (host.includes("zoho.")) return "zoho";

  const domain = address.trim().toLowerCase().split("@").at(-1);
  if (domain === "gmail.com" || domain === "googlemail.com") return "gmail";
  if (["outlook.com", "hotmail.com", "live.com", "office365.com"].includes(domain ?? "") || domain?.endsWith(".onmicrosoft.com")) return "microsoft";
  if (domain === "yahoo.com" || domain?.startsWith("yahoo.")) return "yahoo";
  if (domain === "icloud.com" || domain === "me.com" || domain === "mac.com") return "icloud";
  if (domain?.endsWith("zoho.com") || domain?.endsWith("zohomail.com")) return "zoho";
  return "choose";
}

function ProviderSpecificSteps({ provider, direction }: { provider: EmailProviderId; direction: EmailDirection }): ReactNode {
  if (provider === "gmail" || provider === "google_workspace") {
    if (direction === "inbox") {
      return (
        <>
          <p>Use your full email address as the username.</p>
          <ol>
            <li>In Gmail, open <strong>Settings → See all settings → Forwarding and POP/IMAP</strong> and confirm IMAP access is available.</li>
            <li>In your Google Account, turn on 2-Step Verification, then create an app password.</li>
            <li>Paste the 16-character app password here without spaces. Do not use your normal Google password.</li>
          </ol>
          <p><a href="https://myaccount.google.com/apppasswords" target="_blank" rel="noreferrer">Open Google App Passwords</a>. Google Workspace admins can restrict app passwords.</p>
        </>
      );
    }
    return (
      <>
        <p>Use your full email address and the same app password as the inbox.</p>
        <ol>
          <li>Create the app password from your Google Account after enabling 2-Step Verification.</li>
          <li>Paste the 16-character app password without spaces. Your normal Google password will not work here.</li>
        </ol>
        <p><a href="https://myaccount.google.com/apppasswords" target="_blank" rel="noreferrer">Open Google App Passwords</a>. Workspace administrators can restrict app passwords.</p>
      </>
    );
  }

  if (provider === "microsoft") {
    return (
      <>
        <p>Use the prefilled Microsoft server and port with your full Microsoft email address. Your organization must allow IMAP access and SMTP AUTH for sending.</p>
        <p>Microsoft may block password-based mail access or require OAuth. This form currently uses IMAP/SMTP credentials and does not provide a Microsoft sign-in flow; if Microsoft rejects the credentials, ask your administrator whether these protocols are enabled.</p>
      </>
    );
  }

  if (provider === "yahoo" || provider === "icloud") {
    return (
      <>
        <p>Use your full email address as the username. These providers generally require an app-specific password when connecting an external mail app.</p>
        <p>Create an app password in your provider account’s security settings, then enter it here instead of your normal account password. Use the same app password for inbox and outbox.</p>
      </>
    );
  }

  if (provider === "zoho") {
    return (
      <>
        <p>Use your full Zoho email address. The suggested servers use Zoho’s common US endpoints; accounts in another data center may have different server names.</p>
        <p>Check Zoho Mail’s IMAP/SMTP settings and use an app password if your account has multi-factor authentication enabled.</p>
      </>
    );
  }

  if (provider === "custom") {
    return (
      <>
        <p>Get the incoming IMAP and outgoing SMTP host names from your email or hosting provider. Use the secure ports shown in their instructions; common values are IMAP <code>993</code> (SSL/TLS) and SMTP <code>587</code> (STARTTLS).</p>
        <p>If your address uses a company domain, choose the company’s mail host here—not just the domain shown after @. For example, a custom company address hosted by Google uses the Google Workspace option.</p>
      </>
    );
  }

  return <p>Choose your email provider above to see its server settings and account-specific steps.</p>;
}

export function EmailProviderHelp({ provider, direction }: { provider: EmailProviderId; direction: EmailDirection }) {
  const title = direction === "inbox" ? "Connect the inbox" : "Connect the outbox";
  const host = getEmailProviderPreset(provider);
  const server = direction === "inbox" ? host?.inboxHost : host?.outboxHost;
  const port = direction === "inbox" ? host?.inboxPort : host?.outboxPort;
  const security = direction === "inbox" ? "SSL/TLS" : "STARTTLS";
  return (
    <div className="grid gap-2 text-sm leading-6">
      <strong>{title}{host ? ` · ${host.label}` : ""}</strong>
      {server ? <p>Server: <code>{server}</code> · Port: <code>{port}</code> · Security: {security}.</p> : null}
      <ProviderSpecificSteps provider={provider} direction={direction} />
    </div>
  );
}
