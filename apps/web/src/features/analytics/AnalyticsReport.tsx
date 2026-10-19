import { formatNumber, formatPercent } from "@/shared/lib/format";
import type { Analytics } from "./api";
import { ChannelBreakdown } from "./ChannelBreakdown";
import { HandlingBreakdown } from "./HandlingBreakdown";
import { HeadlineCards } from "./HeadlineCards";
import { handlingShares } from "./metrics";
import { Metric, MetricGroup } from "./MetricGroup";
import { periodLabel, type PeriodDays } from "./period";

function hasActivity(data: Analytics): boolean {
  const { conversations: c, escalations: e, drafts: d, leads: l, handoffs, knowledge_gaps: k, outbound: o, contact_capture: capture, follow_up: f } = data;
  const total = c.inbound_messages + c.resolved + e.created + d.created + l.created + handoffs.count + k.open + k.resolved + o.confirmed + o.failed + o.dead + capture.shown + f.completed + f.missed;
  return total > 0 || data.channel_health.some((channel) => channel.failed_or_unknown > 0);
}

/** Every figure from GET /analytics: the headline answers first, then detail grouped by the question it answers. */
export function AnalyticsReport({ data, days }: { data: Analytics; days: PeriodDays }) {
  const { conversations: c, escalations: e, drafts: d, leads: l, handoffs, knowledge_gaps: k, outbound: o, contact_capture: capture, follow_up: followUp } = data;
  const period = periodLabel(days);
  const shares = handlingShares(data.handled_by);
  return (
    <>
      {!hasActivity(data) && <p role="status" className="rounded-xl border border-dashed border-border bg-muted/30 p-4 text-sm text-muted-foreground">No activity was recorded in this period. Live workload and channel health below reflect the records currently stored.</p>}
      <HeadlineCards data={data} shares={shares} />

      <div className="grid gap-4 lg:grid-cols-2">
        <HandlingBreakdown shares={shares} periodLabel={period} />
        <ChannelBreakdown byChannel={c.inbound_by_channel} periodLabel={period} />
      </div>

      <MetricGroup title="Workload right now" description="Live counts, not limited to the period">
        <Metric label="Active conversations" value={formatNumber(c.active)} hint="Not resolved or archived" />
        <Metric label="Open" value={formatNumber(c.open)} hint="Active conversations with status Open" />
        <Metric label="Needs attention" value={formatNumber(c.needs_attention)} hint="Escalated for a person" />
        <Metric label="Unassigned" value={formatNumber(c.unassigned)} hint="Active conversations without an owner" />
      </MetricGroup>

      <MetricGroup title="Conversations and escalations" description={period}>
        <Metric label="Inbound messages" value={formatNumber(c.inbound_messages)} hint="Customer messages received" />
        <Metric label="Resolved" value={formatNumber(c.resolved)} hint="Conversations marked resolved" />
        <Metric label="Handoffs" value={formatNumber(handoffs.count)} hint="Escalation records created in the period" />
        <Metric label="Escalations raised" value={formatNumber(e.created)} hint="By message rules, escalation rules or teammates" />
        <Metric label="Past SLA, still unresolved" value={formatNumber(e.missed_slas)} hint="Of those, SLA has passed and the conversation is not yet resolved" />
      </MetricGroup>

      <MetricGroup title="AI replies" description="AI suggestions and their recorded outcomes, whether sent automatically or by a teammate. Fixed known answers are excluded.">
        <Metric label="Drafts created" value={formatNumber(d.created)} hint={`Suggested by the assistant, ${period.toLowerCase()}`} />
        <Metric label="Sent" value={formatNumber(d.sent)} hint="Submitted to a channel provider" />
        <Metric label="Rejected" value={formatNumber(d.rejected)} hint="Discarded by a teammate" />
        <Metric label="Edited, not yet sent" value={formatNumber(d.edited)} hint="Changed by a teammate and still awaiting a decision" />
      </MetricGroup>

      <MetricGroup title="Knowledge gaps" description={period}>
        <Metric label="Open questions" value={formatNumber(k.open)} hint="Unanswered-question records not dismissed" />
        <Metric label="Resolved questions" value={formatNumber(k.resolved)} hint="Unanswered-question records dismissed after resolution" />
      </MetricGroup>

      <MetricGroup title="Pipeline" description={period}>
        <Metric label="Leads created" value={formatNumber(l.created)} hint="New opportunities" />
        <Metric label="Won" value={formatNumber(l.won)} hint="Closed as won in the period" />
        <Metric label="Lost" value={formatNumber(l.lost)} hint="Closed as lost in the period" />
        <Metric label="Win rate" value={formatPercent(l.win_rate_percent)} hint="Won ÷ (won + lost)" />
        <Metric label="Completed within SLA" value={formatNumber(followUp.completed)} hint="Lead follow-ups or handoffs with a teammate reply by the due time" />
        <Metric label="Missed" value={formatNumber(followUp.missed)} hint="Due lead follow-ups or handoffs without a reply by the due time" />
      </MetricGroup>

      <MetricGroup title="Contact capture" description={period}>
        <Metric label="Requests shown" value={formatNumber(capture.shown)} hint="Contact-request messages shown in the period, including completed requests" />
        <Metric label="Answered" value={formatNumber(capture.answered)} hint="Shown requests whose persisted visitor state is answered" />
        <Metric label="Skipped" value={formatNumber(capture.skipped)} hint="Shown requests whose persisted visitor state is skipped" />
      </MetricGroup>

      <MetricGroup title="Delivery and channel health" description="Last inbound is all time; failed or unknown outbound messages are within the selected period.">
        {data.channel_health.length === 0
          ? <Metric label="Channels" value="—" hint="No channel accounts are connected" />
          : data.channel_health.map((channel) => <Metric key={channel.channel} label={`${channel.channel} · last inbound`} value={channel.last_inbound_at ? new Date(channel.last_inbound_at).toLocaleString() : "Never"} hint={`${formatNumber(channel.failed_or_unknown)} failed or unknown outbound messages in the ${period.toLowerCase()}`} />)}
        <Metric label="Webhooks confirmed" value={formatNumber(o.confirmed)} hint="Outbound delivery records in confirmed state" />
        <Metric label="Webhooks failed" value={formatNumber(o.failed)} hint="Failed delivery records below the five-attempt limit" />
        <Metric label="Webhooks dead" value={formatNumber(o.dead)} hint="Failed delivery records at the five-attempt limit" />
      </MetricGroup>
    </>
  );
}
