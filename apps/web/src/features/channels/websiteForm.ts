import type { WebsiteChannelInput } from "./api";

export interface WebsiteDraft {
  name: string;
  allowedOrigins: string;
}

export interface WebsiteFieldErrors {
  name?: string;
  allowedOrigins?: string;
}

export function websiteDraftFrom(channel: { name: string; settings?: unknown } | undefined): WebsiteDraft {
  const settings = channel?.settings;
  const allowedOrigins = typeof settings === "object" && settings !== null && "allowed_origins" in settings
    ? (Array.isArray(settings.allowed_origins) ? settings.allowed_origins : []).filter((origin): origin is string => typeof origin === "string").join("\n")
    : "";
  return { name: channel?.name ?? "", allowedOrigins };
}

/** Checks a bare site origin. Production sites use HTTPS; HTTP is limited to loopback development hosts. */
export function validateWebsiteDraft(draft: WebsiteDraft): WebsiteFieldErrors {
  const errors: WebsiteFieldErrors = {};
  if (!draft.name.trim()) errors.name = "Enter a display name.";
  const origins = draft.allowedOrigins.split(/[\n,]/).map((origin) => origin.trim()).filter(Boolean);
  if (origins.length === 0) {
    errors.allowedOrigins = "Add at least one allowed origin.";
    return errors;
  }
  if (origins.length > 20) {
    errors.allowedOrigins = "Add no more than 20 origins.";
    return errors;
  }
  const seen = new Set<string>();
  for (const origin of origins) {
    let parsed: URL;
    try {
      parsed = new URL(origin);
    } catch {
      errors.allowedOrigins = `Enter a full origin such as https://example.com. Invalid value: ${origin}`;
      return errors;
    }
    const localHost = ["localhost", "127.0.0.1", "[::1]", "::1"].includes(parsed.hostname.toLowerCase());
    if ((parsed.protocol !== "https:" && !(parsed.protocol === "http:" && localHost)) || parsed.origin !== origin) {
      errors.allowedOrigins = `Use a bare HTTPS origin (HTTP is allowed for localhost). Invalid value: ${origin}`;
      return errors;
    }
    if (seen.has(parsed.origin)) {
      errors.allowedOrigins = `Remove duplicate origin: ${origin}`;
      return errors;
    }
    seen.add(parsed.origin);
  }
  return errors;
}

export function toWebsiteInput(draft: WebsiteDraft): WebsiteChannelInput {
  return {
    name: draft.name.trim(),
    settings: { allowed_origins: draft.allowedOrigins.split(/[\n,]/).map((origin) => origin.trim()).filter(Boolean) },
  };
}
