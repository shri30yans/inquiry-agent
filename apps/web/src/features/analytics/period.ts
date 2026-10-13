/** The only ranges GET /analytics accepts (internal/httpapi/analytics.go). */
export const PERIODS = [7, 30, 90] as const;
export type PeriodDays = (typeof PERIODS)[number];

export const DEFAULT_PERIOD: PeriodDays = 30;

export function parsePeriod(raw: string | null): PeriodDays {
  return PERIODS.find((days) => String(days) === raw) ?? DEFAULT_PERIOD;
}

export function periodLabel(days: PeriodDays): string {
  return `Last ${days} days`;
}
