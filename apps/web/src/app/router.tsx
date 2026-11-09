import { createBrowserRouter, Navigate, type RouteObject } from "react-router";
import { AuthPage } from "@/features/session/AuthPage";
import { JoinPage } from "@/features/session/JoinPage";
import { ForgotPasswordPage, ResetPasswordPage } from "@/features/session/RecoveryPages";
import { NotFound } from "./NotFound";
import { LoadingState } from "@/shared/ui/loading-state";
import { AccountLayout } from "./shell/WorkspaceLayout";
import { HandlingLayout } from "@/features/handling/HandlingLayout";
import { SettingsLayout } from "./shell/SettingsLayout";
import { PeopleLayout } from "./shell/PeopleLayout";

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
          { index: true, lazy: () => import("@/app/pages/overview/OverviewPage").then((m) => ({ Component: m.OverviewPage })) },
          { path: "inbox/:conversationId?", lazy: () => import("@/app/pages/inbox/InboxPage").then((m) => ({ Component: m.InboxPage })) },
          { path: "inbox/attention", lazy: () => import("@/app/pages/inbox/EscalationsPage").then((m) => ({ Component: m.EscalationsPage })) },
          {
            path: "people",
            element: <PeopleLayout />,
            children: [
              { index: true, lazy: () => import("@/features/contacts/ContactsPage").then((m) => ({ Component: m.ContactsPage })) },
              { path: "leads", lazy: () => import("@/features/pipeline/PipelinePage").then((m) => ({ Component: m.PipelinePage })) },
              { path: ":contactId", lazy: () => import("@/features/contacts/ContactsPage").then((m) => ({ Component: m.ContactsPage })) },
            ],
          },
          { path: "setup/email", lazy: () => import("@/features/autoreply/AutoReplySetupPage").then((m) => ({ Component: m.AutoReplySetupPage })) },
          { path: "channels", lazy: () => import("@/features/channels/ChannelsSettings").then((m) => ({ Component: m.ChannelsSettings })) },
          { path: "channels/:channelId/handling", lazy: () => import("@/app/pages/handling/ChannelHandlingSettingsPage").then((m) => ({ Component: m.ChannelHandlingSettingsPage })) },
          { path: "channels/:channelId/install", lazy: () => import("@/features/channels/WebsiteInstallationPage").then((m) => ({ Component: m.WebsiteInstallationPage })) },
          { path: "channels/:channelId/widget", lazy: () => import("@/features/channels/WebsiteWidgetSettingsPage").then((m) => ({ Component: m.WebsiteWidgetSettingsPage })) },
          {
            path: "assistant",
            element: <HandlingLayout />,
            children: [
              { index: true, lazy: () => import("@/app/pages/handling/HandlingOverview").then((m) => ({ Component: m.HandlingOverview })) },
              { path: "rules/:workflowId?", lazy: () => import("@/features/automations/MessageRulesPage").then((m) => ({ Component: m.MessageRulesPage })) },
              { path: "policies/:policyId?", lazy: () => import("@/app/pages/handling/ResponsePoliciesPage").then((m) => ({ Component: m.ResponsePoliciesPage })) },
              { path: "agents/:agentId?", lazy: () => import("@/app/pages/handling/AgentsPage").then((m) => ({ Component: m.AgentsPage })) },
              { path: "test", lazy: () => import("@/features/testlab/TestLabPage").then((m) => ({ Component: m.TestLabPage })) },
              { path: "escalations", lazy: () => import("@/app/pages/handling/EscalationSettingsPage").then((m) => ({ Component: m.EscalationSettingsPage })) },
              { path: "knowledge", lazy: () => import("@/features/knowledge/KnowledgePage").then((m) => ({ Component: m.KnowledgePage })) },
              { path: "replies", lazy: () => import("@/features/templates/SavedRepliesSettings").then((m) => ({ Component: m.SavedRepliesSettings })) },
            ],
          },
          { path: "insights", lazy: () => import("@/features/analytics/AnalyticsPage").then((m) => ({ Component: m.AnalyticsPage })) },
          {
            path: "settings",
            element: <SettingsLayout />,
            children: [
              { index: true, element: <Navigate to="team" replace /> },
              { path: "team", lazy: () => import("@/features/team/TeamSettings").then((m) => ({ Component: m.TeamSettings })) },
            ],
          },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
  { path: "*", element: <NotFound /> },
];

export const router = createBrowserRouter(appRoutes);
