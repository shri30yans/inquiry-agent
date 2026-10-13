import { createBrowserRouter, Navigate } from "react-router";
import { AuthPage } from "@/features/session/AuthPage";
import { JoinPage } from "@/features/session/JoinPage";
import { NotFound } from "./NotFound";
import { SessionHome, WorkspaceLayout } from "./shell/WorkspaceLayout";
import { SettingsLayout } from "./shell/SettingsLayout";

/**
 * All application routes live under /app. A workspace id leads every
 * signed-in path so links to tenant data always open in the right workspace.
 * Screens are loaded on demand so each feature ships as its own bundle.
 */
export const router = createBrowserRouter([
  {
    path: "/app",
    children: [
      { index: true, element: <SessionHome /> },
      { path: "login", element: <AuthPage mode="login" /> },
      { path: "signup", element: <AuthPage mode="signup" /> },
      { path: "join", element: <JoinPage /> },
      {
        path: ":workspaceId",
        element: <WorkspaceLayout />,
        children: [
          { index: true, lazy: () => import("@/features/overview/OverviewPage").then((m) => ({ Component: m.OverviewPage })) },
          { path: "inbox/:conversationId?", lazy: () => import("@/features/inbox/InboxPage").then((m) => ({ Component: m.InboxPage })) },
          { path: "escalations", lazy: () => import("@/features/escalations/EscalationsPage").then((m) => ({ Component: m.EscalationsPage })) },
          { path: "pipeline", lazy: () => import("@/features/pipeline/PipelinePage").then((m) => ({ Component: m.PipelinePage })) },
          { path: "contacts/:contactId?", lazy: () => import("@/features/contacts/ContactsPage").then((m) => ({ Component: m.ContactsPage })) },
          { path: "automations/:workflowId?", lazy: () => import("@/features/automations/AutomationsPage").then((m) => ({ Component: m.AutomationsPage })) },
          { path: "knowledge", lazy: () => import("@/features/knowledge/KnowledgePage").then((m) => ({ Component: m.KnowledgePage })) },
          { path: "analytics", lazy: () => import("@/features/analytics/AnalyticsPage").then((m) => ({ Component: m.AnalyticsPage })) },
          {
            path: "settings",
            element: <SettingsLayout />,
            children: [
              { index: true, element: <Navigate to="channels" replace /> },
              { path: "team", lazy: () => import("@/features/team/TeamSettings").then((m) => ({ Component: m.TeamSettings })) },
              { path: "channels", lazy: () => import("@/features/channels/ChannelsSettings").then((m) => ({ Component: m.ChannelsSettings })) },
              { path: "assistant", lazy: () => import("@/features/assistant/AssistantSettings").then((m) => ({ Component: m.AssistantSettings })) },
              { path: "escalation-rules", lazy: () => import("@/features/escalations/EscalationRulesSettings").then((m) => ({ Component: m.EscalationRulesSettings })) },
              { path: "email-replies", lazy: () => import("@/features/templates/EmailRepliesSettings").then((m) => ({ Component: m.EmailRepliesSettings })) },
              { path: "whatsapp-templates", lazy: () => import("@/features/templates/WhatsAppTemplatesSettings").then((m) => ({ Component: m.WhatsAppTemplatesSettings })) },
            ],
          },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
  { path: "*", element: <NotFound /> },
]);
