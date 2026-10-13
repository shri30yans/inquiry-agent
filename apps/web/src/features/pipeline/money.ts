/**
 * Lead values are stored in minor units (cents, pence, yen) of an ISO 4217
 * currency. Intl tells us how many minor digits a currency uses.
 */

const DEFAULT_DIGITS = 2;

export function currencyDigits(currency: string): number {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? DEFAULT_DIGITS;
  } catch {
    return DEFAULT_DIGITS;
  }
}

export function formatMoney(minor: number, currency: string): string {
  const digits = currencyDigits(currency);
  const major = minor / 10 ** digits;
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency, maximumFractionDigits: digits }).format(major);
  } catch {
    return `${currency} ${major.toFixed(digits)}`;
  }
}

/** The editable major-unit text for a stored value, e.g. 125000 USD → "1250.00". */
export function toMajorInput(minor: number, currency: string): string {
  const digits = currencyDigits(currency);
  return (minor / 10 ** digits).toFixed(digits);
}

/**
 * Parses a typed amount into minor units. Returns null for an empty amount and
 * undefined when the text is not a non-negative amount with at most the
 * currency's minor digits.
 */
export function parseMajorInput(text: string, currency: string): number | null | undefined {
  const value = text.trim();
  if (value === "") return null;
  const digits = currencyDigits(currency);
  const pattern = digits > 0 ? new RegExp(`^\\d+(\\.\\d{0,${digits}})?$`) : /^\d+$/;
  if (!pattern.test(value)) return undefined;
  const [whole = "0", fraction = ""] = value.split(".");
  const minor = Number(whole) * 10 ** digits + Number(fraction.padEnd(digits, "0") || "0");
  return Number.isSafeInteger(minor) ? minor : undefined;
}

/** Sums values per currency, skipping leads without a value. */
export function totalsByCurrency(items: readonly { value_minor: number | null; currency: string }[]): Map<string, number> {
  const totals = new Map<string, number>();
  for (const item of items) {
    if (item.value_minor === null) continue;
    totals.set(item.currency, (totals.get(item.currency) ?? 0) + item.value_minor);
  }
  return totals;
}

export function formatTotals(totals: Map<string, number>): string {
  return [...totals].map(([currency, minor]) => formatMoney(minor, currency)).join(" · ");
}
