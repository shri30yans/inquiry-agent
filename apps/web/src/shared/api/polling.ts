/** Refresh status data only while the page is visible; inactive tabs do no polling work. */
export const visibleStatusPolling = {
  refetchInterval: 30_000,
  refetchIntervalInBackground: false,
} as const;
