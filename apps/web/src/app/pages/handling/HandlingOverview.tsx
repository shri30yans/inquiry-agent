import {
  ArrowRight,
  Bot,
  BookOpen,
  ListFilter,
  Radio,
  ShieldCheck,
  Siren,
} from "lucide-react";
import { Link } from "react-router";
import { useAccountPath } from "@/features/session/workspace";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { PageHeader } from "@/shared/ui/page-header";

const sections = [
  {
    to: "rules",
    icon: ListFilter,
    label: "Message rules",
    question: "If a customer says this, what should happen?",
    example:
      "If the message contains “billing”, assign it to your billing teammate.",
    action: "Build a message rule",
  },
  {
    to: "policies",
    icon: ShieldCheck,
    label: "Response policies",
    question: "Who should reply, and who needs approval?",
    example:
      "Let your team reply, use fixed known answers, or add optional AI. Choose approval and reuse the policy across channels.",
    action: "Choose response behavior",
  },
  {
    to: "escalations",
    icon: Siren,
    label: "Escalation rules",
    question: "When does a person need to step in?",
    example:
      "Flag “urgent” for a person, assign an owner, and set a response deadline. Enable each rule in the response policies that need it.",
    action: "Set up escalation",
  },
  {
    to: "agents",
    icon: Bot,
    label: "AI agents",
    question: "How should the AI speak and behave?",
    example:
      "Give an agent a name, guidance, and safety boundaries. Select one in any policy that uses AI.",
    action: "Configure an AI agent",
  },
  {
    to: "knowledge",
    icon: BookOpen,
    label: "Knowledge",
    question: "What information can the AI use?",
    example:
      "Publish approved information for AI drafts. Knowledge supports the agent; message rules control routing.",
    action: "Manage knowledge",
  },
];

export function HandlingOverview() {
  const path = useAccountPath();
  return (
    <div className="grid gap-6 p-4 sm:p-6">
      <PageHeader title="Assistant" description="Control fixed answers, AI behavior, routing rules, and when a teammate takes over." />
      <Card><CardHeader><CardTitle>From message to response</CardTitle><CardDescription>Channel settings connect the inbox. Handling settings decide what your team does next.</CardDescription></CardHeader><CardContent>
        <ol className="grid gap-4 md:grid-cols-3">
          {[
            [
              "01",
              "Connect a channel",
              "Email, WhatsApp, or website chat receives the message.",
            ],
            [
              "02",
              "Match and route",
              "Published message rules apply actions. The selected policy’s escalation rules flag phrases that need a person.",
            ],
            [
              "03",
              "Follow the response policy",
              "Use human replies, exact known answers, then optional AI. The selected policy controls approval. Escalated messages stay with your team.",
            ],
          ].map(([number, title, body]) => (
            <li key={number} className="rounded-lg bg-muted/60 p-4">
              <span className="text-xs font-semibold text-primary">
                {number}
              </span>
              <h3 className="mt-3 text-sm font-semibold">{title}</h3>
              <p className="mt-2 text-sm text-muted-foreground">{body}</p>
            </li>
          ))}
        </ol>
      </CardContent></Card>
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {sections.map(
          ({ to, icon: Icon, label, question, example, action }) => (
            <Link
              key={to}
              to={path("assistant", to)}
              className="group flex flex-col rounded-xl border border-border bg-card p-6 text-foreground no-underline shadow-[var(--shadow-card)] transition-colors hover:border-primary/40"
            >
              <Icon size={22} className="text-primary" aria-hidden />
              <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {label}
              </p>
              <h2 className="mt-2 text-lg font-semibold tracking-tight">
                {question}
              </h2>
              <p className="mb-6 mt-3 text-sm leading-relaxed text-muted-foreground">
                {example}
              </p>
              <span className="mt-auto flex items-center justify-between text-sm font-medium text-primary">
                {action}
                <ArrowRight size={16} aria-hidden />
              </span>
            </Link>
          ),
        )}
        <Link
          to={path("channels")}
          className="flex flex-col rounded-xl border border-dashed border-border p-6 text-foreground no-underline hover:bg-muted"
        >
          <Radio size={22} className="text-muted-foreground" aria-hidden />
          <h2 className="mt-5 text-lg font-semibold">
            Apply a policy to a channel
          </h2>
          <p className="mt-3 text-sm text-muted-foreground">
            Each channel uses one response policy. Connection details and widget
            appearance live with the channel.
          </p>
          <span className="mt-auto pt-6 text-sm font-medium text-primary">
            Open channels →
          </span>
        </Link>
      </div>
    </div>
  );
}
