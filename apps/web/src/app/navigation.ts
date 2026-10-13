import type { LucideIcon } from "lucide-react";
import { BarChart3, BookOpen, Home, Inbox, KanbanSquare, Settings, Siren, Users, Workflow } from "lucide-react";

export interface NavItem {
  label: string;
  /** Path relative to the workspace root; "" is the workspace home. */
  to: string;
  icon: LucideIcon;
}

export interface NavGroup {
  label: string;
  items: NavItem[];
}

/**
 * Primary navigation, grouped by the job a person is doing: working through
 * customers, shaping what runs automatically, and understanding results.
 * Configuration lives under Settings rather than beside daily work.
 */
export const navigation: NavGroup[] = [
  {
    label: "Work",
    items: [
      { label: "Home", to: "", icon: Home },
      { label: "Inbox", to: "inbox", icon: Inbox },
      { label: "Needs attention", to: "escalations", icon: Siren },
      { label: "Pipeline", to: "pipeline", icon: KanbanSquare },
      { label: "Contacts", to: "contacts", icon: Users },
    ],
  },
  {
    label: "Automate",
    items: [
      { label: "Automations", to: "automations", icon: Workflow },
      { label: "Knowledge", to: "knowledge", icon: BookOpen },
    ],
  },
  {
    label: "Insights",
    items: [{ label: "Analytics", to: "analytics", icon: BarChart3 }],
  },
];

export const settingsItem: NavItem = { label: "Settings", to: "settings", icon: Settings };

export interface SettingsSection {
  label: string;
  to: string;
  description: string;
}

export const settingsSections: SettingsSection[] = [
  { label: "Channels", to: "channels", description: "Email inboxes and WhatsApp numbers" },
  { label: "Team", to: "team", description: "Teammates, roles and invite links" },
  { label: "Reply assistant", to: "assistant", description: "AI reply drafts and instructions" },
  { label: "Escalation rules", to: "escalation-rules", description: "Phrases that need a person, with SLAs" },
  { label: "Email replies", to: "email-replies", description: "Saved email snippets" },
  { label: "WhatsApp templates", to: "whatsapp-templates", description: "Approved Meta message templates" },
];
