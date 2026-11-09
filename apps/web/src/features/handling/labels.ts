import type { HandlingResponseMode } from "./api";
export const responseModeLabels: Record<HandlingResponseMode,string> = {human:"Human team",draft_only:"Review before sending",safe_auto:"Send eligible safe replies"};
