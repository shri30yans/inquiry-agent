import type { Channel } from "@/shared/api/channelTypes";
import type { EmailChannelInput, EmailDirection, MailServerSetup } from "./api";

/** Form values for one direction. Passwords are never prefilled from the server. */
export interface DirectionDraft {
  server: string;
  port: string;
  username: string;
  password: string;
}

export interface EmailDraft {
  address: string;
  name: string;
  inbox: DirectionDraft;
  outbox: DirectionDraft;
}

export type EmailFieldErrors = Partial<Record<"address" | "server" | "port" | "password", string>>;

/** Conventional ports for the server's default TLS modes: IMAP over TLS, SMTP with STARTTLS. */
export const DEFAULT_PORTS: Record<EmailDirection, number> = { inbox: 993, outbox: 587 };

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+$/;

function directionDraft(setup: MailServerSetup | undefined, direction: EmailDirection): DirectionDraft {
  return {
    server: setup?.server ?? "",
    port: String(setup?.port || DEFAULT_PORTS[direction]),
    username: setup?.username ?? "",
    password: "",
  };
}

export function emailDraftFrom(channel: Channel | undefined): EmailDraft {
  return {
    address: channel?.address ?? "",
    name: channel?.name ?? "",
    inbox: directionDraft(channel?.email_setup?.inbox, "inbox"),
    outbox: directionDraft(channel?.email_setup?.outbox, "outbox"),
  };
}

export function parsePort(value: string): number | null {
  if (!/^\d+$/.test(value.trim())) return null;
  const port = Number(value);
  return port >= 1 && port <= 65535 ? port : null;
}

/**
 * Validates the fields one direction needs. A password is required only when
 * nothing is saved for this direction yet; otherwise blank keeps the saved one.
 */
export function validateDirection(draft: EmailDraft, direction: EmailDirection, passwordRequired: boolean): EmailFieldErrors {
  const values = draft[direction];
  const errors: EmailFieldErrors = {};
  if (!EMAIL_PATTERN.test(draft.address.trim())) errors.address = "Enter the email address customers write to, like support@example.com.";
  if (!values.server.trim()) errors.server = "Enter the mail server host name.";
  if (parsePort(values.port) === null) errors.port = "Enter a port between 1 and 65535.";
  if (passwordRequired && !values.password.trim()) errors.password = "Enter the password or app password for this mailbox.";
  return errors;
}

function setupFrom(values: DirectionDraft, address: string): MailServerSetup {
  return {
    server: values.server.trim(),
    port: parsePort(values.port) ?? 0,
    username: values.username.trim() || address,
  };
}

/**
 * Builds the request for one direction. The server applies only that
 * direction's settings, so only its password is sent; a blank username falls
 * back to the email address.
 */
export function toEmailInput(draft: EmailDraft, direction: EmailDirection): EmailChannelInput {
  const address = draft.address.trim();
  return {
    address,
    name: draft.name.trim(),
    email_setup: { inbox: setupFrom(draft.inbox, address), outbox: setupFrom(draft.outbox, address) },
    email_credentials: { inbox: "", outbox: "", [direction]: draft[direction].password },
  };
}
