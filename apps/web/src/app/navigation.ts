import type { LucideIcon } from "lucide-react";
import { BarChart3, Bot, CalendarDays, Inbox, Radio, Settings, Users } from "lucide-react";
import type { SectionItem } from "@/shared/ui/section-navigation";

export interface NavItem {
  label: string;
  /** Path relative to the account root; an empty path is Today. */
  to: string;
  icon: LucideIcon;
}

/** Primary navigation follows the work a teammate needs to do. */
export const navigation: NavItem[] = [
  { label: "Today", to: "", icon: CalendarDays },
  { label: "Inbox", to: "inbox", icon: Inbox },
  { label: "Assistant", to: "assistant", icon: Bot },
  { label: "People", to: "people", icon: Users },
  { label: "Channels", to: "channels", icon: Radio },
  { label: "Insights", to: "insights", icon: BarChart3 },
];

export const settingsItem: NavItem = { label: "Settings", to: "settings", icon: Settings };

export const peopleSections: SectionItem[] = [
  { label: "People", to: "people", end: true, matches: (pathname) => pathname === "/app/people" || (/^\/app\/people\/[^/]+$/.test(pathname) && pathname !== "/app/people/leads") },
  { label: "Leads", to: "people/leads" },
];

export const settingsSections: SectionItem[] = [
  { label: "Team", to: "settings/team", description: "Teammates, roles and invite links" },
];
