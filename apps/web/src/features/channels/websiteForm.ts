import type { WebsiteChannelInput, WebsiteWidgetSettings } from "./api";

export const DEFAULT_WEBSITE_WIDGET: WebsiteWidgetSettings = {
  launcher_label: "Chat",
  title: "Chat with us",
  greeting: "Hi there! How can we help?",
  color: "#2563eb",
  secondary_color: "#0f8278",
  roundness: "rounded",
  send_icon: "arrow-up",
};

export function widgetForegroundColor(color: string): string {
  if (!/^#[0-9a-f]{6}$/i.test(color)) return "#ffffff";
  const channels = [1, 3, 5].map((index) => Number.parseInt(color.slice(index, index + 2), 16) / 255);
  const [red = 0, green = 0, blue = 0] = channels.map((value) =>
    value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4,
  );
  const luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  const whiteContrast = 1.05 / (luminance + 0.05);
  const darkContrast = (luminance + 0.05) / 0.05;
  return whiteContrast >= darkContrast ? "#ffffff" : "#111827";
}

export interface WebsiteDraft {
  name: string;
  allowedOrigins: string;
  widget: WebsiteWidgetSettings;
}

export interface WebsiteFieldErrors {
  name?: string;
  allowedOrigins?: string;
  widgetLauncherLabel?: string;
  widgetTitle?: string;
  widgetGreeting?: string;
  widgetColor?: string;
  widgetSecondaryColor?: string;
  widgetRoundness?: string;
  widgetSendIcon?: string;
}

export function websiteDraftFrom(channel: { name: string; settings?: unknown } | undefined): WebsiteDraft {
  const settings = channel?.settings;
  const record = typeof settings === "object" && settings !== null ? settings as Record<string, unknown> : {};
  const allowedOrigins = (Array.isArray(record.allowed_origins) ? record.allowed_origins : [])
    .filter((origin): origin is string => typeof origin === "string")
    .join("\n");
  const rawWidget = typeof record.widget === "object" && record.widget !== null
    ? record.widget as Partial<WebsiteWidgetSettings>
    : {};
  return {
    name: channel?.name ?? "",
    allowedOrigins,
    widget: {
      launcher_label: configuredText(rawWidget.launcher_label, DEFAULT_WEBSITE_WIDGET.launcher_label),
      title: configuredText(rawWidget.title, DEFAULT_WEBSITE_WIDGET.title),
      greeting: configuredText(rawWidget.greeting, DEFAULT_WEBSITE_WIDGET.greeting),
      color: configuredText(rawWidget.color, DEFAULT_WEBSITE_WIDGET.color),
      secondary_color: configuredText(rawWidget.secondary_color, DEFAULT_WEBSITE_WIDGET.secondary_color),
      roundness: configuredChoice(rawWidget.roundness, ["rounded", "soft", "square"], DEFAULT_WEBSITE_WIDGET.roundness),
      send_icon: configuredChoice(rawWidget.send_icon, ["arrow-up", "paper-plane", "arrow-right"], DEFAULT_WEBSITE_WIDGET.send_icon),
    },
  };
}

function configuredText(value: unknown, fallback: string): string {
  return typeof value === "string" ? value : fallback;
}

function configuredChoice<const T extends string>(value: unknown, choices: readonly T[], fallback: T): T {
  return choices.find((choice) => choice === value) ?? fallback;
}

/** Checks a bare site origin. Production sites use HTTPS; HTTP is limited to loopback development hosts. */
export function validateWebsiteDraft(draft: WebsiteDraft): WebsiteFieldErrors {
  const errors: WebsiteFieldErrors = {};
  if (!draft.name.trim()) errors.name = "Enter a display name.";
  if (!draft.widget.launcher_label.trim()) errors.widgetLauncherLabel = "Enter a launcher label.";
  else if (hasControlCharacters(draft.widget.launcher_label)) errors.widgetLauncherLabel = "Remove control characters.";
  else if (Array.from(draft.widget.launcher_label.trim()).length > 32) errors.widgetLauncherLabel = "Use 32 characters or fewer.";
  if (!draft.widget.title.trim()) errors.widgetTitle = "Enter a chat title.";
  else if (hasControlCharacters(draft.widget.title)) errors.widgetTitle = "Remove control characters.";
  else if (Array.from(draft.widget.title.trim()).length > 60) errors.widgetTitle = "Use 60 characters or fewer.";
  if (!draft.widget.greeting.trim()) errors.widgetGreeting = "Enter a welcome message.";
  else if (hasControlCharacters(draft.widget.greeting, true)) errors.widgetGreeting = "Remove control characters other than line breaks.";
  else if (Array.from(draft.widget.greeting.trim()).length > 280) errors.widgetGreeting = "Use 280 characters or fewer.";
  if (!/^#[0-9a-f]{6}$/i.test(draft.widget.color)) errors.widgetColor = "Choose a six-digit hex color.";
  if (!/^#[0-9a-f]{6}$/i.test(draft.widget.secondary_color)) errors.widgetSecondaryColor = "Choose a six-digit hex color.";
  if (!["rounded", "soft", "square"].includes(draft.widget.roundness)) errors.widgetRoundness = "Choose a corner style.";
  if (!["arrow-up", "paper-plane", "arrow-right"].includes(draft.widget.send_icon)) errors.widgetSendIcon = "Choose a send icon.";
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

function hasControlCharacters(value: string, allowNewlines = false): boolean {
  return Array.from(value).some((character) => {
    const codePoint = character.charCodeAt(0);
    return (codePoint < 0x20 && !(allowNewlines && codePoint === 0x0a)) || codePoint === 0x7f;
  });
}

export function toWebsiteInput(draft: WebsiteDraft): WebsiteChannelInput {
  return {
    name: draft.name.trim(),
    settings: {
      allowed_origins: draft.allowedOrigins.split(/[\n,]/).map((origin) => origin.trim()).filter(Boolean),
      widget: {
        launcher_label: draft.widget.launcher_label.trim(),
        title: draft.widget.title.trim(),
        greeting: draft.widget.greeting.trim(),
        color: draft.widget.color.toLowerCase(),
        secondary_color: draft.widget.secondary_color.toLowerCase(),
        roundness: draft.widget.roundness,
        send_icon: draft.widget.send_icon,
      },
    },
  };
}
