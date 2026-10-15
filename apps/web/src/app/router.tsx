import { createBrowserRouter, Navigate, type RouteObject } from "react-router";
import { AuthPage } from "@/features/session/AuthPage";
import { JoinPage } from "@/features/session/JoinPage";
import { ForgotPasswordPage, ResetPasswordPage } from "@/features/session/RecoveryPages";
import { NotFound } from "./NotFound";
import { LoadingState } from "@/shared/ui/States";
import { AccountLayout, LegacyAccountRoute } from "./shell/WorkspaceLayout";
import { SettingsLayout } from "./shell/SettingsLayout";

/** Public auth routes and one account-scoped application shell. */
export const appRoutes: RouteObject[] = [
  {
    path: "/app",
    hydrateFallbackElement: <LoadingState label="Opening Inquiry" />,
    children: [
      { path: "login", element: <AuthPage mode="login" /> },
      { path: "signup", element: <AuthPage mode="signup" /> },
      { path: "join", element: <JoinPage /> },
      { path: "forgot-password", element: <ForgotPasswordPage /> },
      { path: "reset-password", element: <ResetPasswordPage /> },
      {
        element: <AccountLayout />,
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
              { path: "saved-replies", lazy: () => import("@/features/templates/SavedRepliesSettings").then((m) => ({ Component: m.SavedRepliesSettings })) },
              { path: "email-replies", element: <Navigate to="../saved-replies" replace relative="path" /> },
              { path: "whatsapp-templates", element: <Navigate to="../saved-replies" replace relative="path" /> },
            ],
          },
          { path: ":legacyWorkspaceId/*", element: <LegacyAccountRoute /> },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
  { path: "*", element: <NotFound /> },
];

export const router = createBrowserRouter(appRoutes);
