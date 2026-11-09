import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const css = readFileSync(resolve(process.cwd(), "src/shared/styles/theme.css"), "utf8");

type Theme = Record<string, string>;

function tokens(selector: string): Theme {
  const start = css.indexOf(`\n${selector} {`);
  const body = css.slice(start, css.indexOf("\n}", start));
  const theme: Theme = {};
  for (const [, name, value] of body.matchAll(/--([a-z-]+):\s*(#[0-9a-f]{6})/gi)) {
    if (name && value) theme[name] = value.toLowerCase();
  }
  return theme;
}

const light = tokens(":root");
const dark = { ...light, ...tokens('[data-theme="dark"]') };

function color(theme: Theme, name: string): string {
  const value = theme[name];
  if (!value) throw new Error(`theme.css defines no hex token --${name}`);
  return value;
}

function luminance(hex: string): number {
  const channels = [1, 3, 5].map((index) => {
    const channel = parseInt(hex.slice(index, index + 2), 16) / 255;
    return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  const [r = 0, g = 0, b = 0] = channels;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const first = luminance(a);
  const second = luminance(b);
  return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05);
}

/** Text pairs need 4.5:1 (WCAG 1.4.3). */
const textPairs: [foreground: string, surface: string][] = [
  ["foreground", "background"], ["card-foreground", "card"], ["popover-foreground", "popover"],
  ["primary-foreground", "primary"], ["secondary-foreground", "secondary"], ["accent-foreground", "accent"],
  ["muted-foreground", "background"], ["muted-foreground", "card"], ["muted-foreground", "muted"],
  ["destructive-foreground", "destructive"], ["destructive", "background"], ["destructive", "card"],
  ["ai-foreground", "ai"], ["ai", "background"], ["ai", "card"], ["ai-muted-foreground", "ai-muted"],
  ["success", "card"], ["success-muted-foreground", "success-muted"],
  ["warning", "card"], ["warning-muted-foreground", "warning-muted"],
  ["info", "card"], ["info-muted-foreground", "info-muted"],
  ["note-muted-foreground", "note-muted"],
  ["sidebar-foreground", "sidebar"], ["sidebar-foreground", "sidebar-accent"],
];

/** Control boundaries and focus indicators need 3:1 (WCAG 1.4.11). */
const boundaryPairs: [boundary: string, surface: string][] = [["input", "background"], ["input", "card"], ["ring", "background"], ["ring", "card"]];

describe.each([["light", light], ["dark", dark]] as const)("%s theme contrast", (_name, theme) => {
  it.each(textPairs)("%s on %s reaches 4.5:1", (foreground, surface) => {
    expect(contrast(color(theme, foreground), color(theme, surface))).toBeGreaterThanOrEqual(4.5);
  });
  it.each(boundaryPairs)("%s against %s reaches 3:1", (boundary, surface) => {
    expect(contrast(color(theme, boundary), color(theme, surface))).toBeGreaterThanOrEqual(3);
  });
});
