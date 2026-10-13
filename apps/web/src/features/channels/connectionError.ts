/**
 * Verification failures arrive as "<family>: <problem>: <detail>", where the
 * family is "email" or "messaging" and <problem> is a ConnectionProblem from
 * internal/integrations/email or internal/integrations/messaging. This turns
 * the code into a remedy while keeping the server's (redacted) detail.
 */
export interface ConnectionFailure {
  remedy: string;
  detail: string;
}

type Family = "email" | "messaging";

const remedies: Record<Family, Record<string, string>> = {
  email: {
    server_unreachable: "The mail server could not be reached. Check the server name and port.",
    tls_mismatch:
      "A secure connection could not be set up. Incoming mail uses SSL/TLS (usually port 993) and outgoing mail uses STARTTLS (usually port 587).",
    invalid_credentials:
      "The server rejected the username or password. If the account uses two-step verification, create an app password, and check that the provider allows IMAP and SMTP access.",
    mailbox_not_found: "Signed in, but the mail folder was not found on the server.",
    not_a_mail_server: "That host did not answer like a mail server. Check the server name and port.",
    timed_out: "The mail server stopped answering. Try again, or check the server name and port.",
    unsupported_configuration: "These settings cannot be used. Check every field and try again.",
    not_implemented: "This mail provider is not supported by this server.",
  },
  messaging: {
    server_unreachable: "Meta's API could not be reached. Try again shortly.",
    tls_mismatch: "A secure connection to Meta's API could not be set up. Try again shortly.",
    timed_out: "Meta's API stopped answering. Try again shortly.",
    invalid_credentials: "Meta rejected the access token. Create a new permanent token and paste it in.",
    permission_denied: "The access token is not allowed to use this number. Grant it access to the WhatsApp Business Account.",
    number_not_configured: "Meta does not recognise this Phone Number ID for the token. Check the Phone Number ID.",
    rate_limited: "Meta is limiting requests right now. Wait a few minutes, then verify again.",
    unsupported_configuration: "These settings cannot be used. Check every field and try again.",
  },
};

const PATTERN = /^(email|messaging): ([a-z_]+)(?:: ([\s\S]*))?$/;

export function describeConnectionFailure(message: string): ConnectionFailure {
  const match = PATTERN.exec(message.trim());
  const prefix = match?.[1];
  const family: Family | undefined = prefix === "email" || prefix === "messaging" ? prefix : undefined;
  const remedy = family && match?.[2] ? remedies[family][match[2]] : undefined;
  if (!match || !remedy) return { remedy: message, detail: "" };
  return { remedy, detail: match[3]?.trim() ?? "" };
}
