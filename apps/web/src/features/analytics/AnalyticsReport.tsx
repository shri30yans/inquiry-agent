import { formatMinutes, formatNumber, formatPercent } from "@/shared/lib/format";
import { Stat } from "@/shared/ui/Stat";
import type { Analytics } from "./api";
import { ChannelBreakdown } from "./ChannelBreakdown";
import { formatHours } from "./metrics";
import { MetricGroup } from "./MetricGroup";
import { periodLabel, type PeriodDays } from "./period";

/** Every figure from GET /analytics, grouped by the question it answers. */
export function AnalyticsReport({ data, days }: { data: Analytics; days: PeriodDays }) {
  const { conversations: c, escalations: e, drafts: d, leads: l } = data;
  const period = periodLabel(days);
  return (
    <>
      <MetricGroup title="Workload right now" description="Live counts, not limited to the period">
        <Stat label="Active conversations" value={formatNumber(c.active)} hint="Not resolved or archived" />
        <Stat label="Open" value={formatNumber(c.open)} hint="Active conversations with status Open" />
        <Stat label="Needs attention" value={formatNumber(c.needs_attention)} hint="Escalated for a person" />
        <Stat label="Unassigned" value={formatNumber(c.unassigned)} hint="Active conversations without an owner" />
      </MetricGroup>

      <MetricGroup title="Conversations" description={period}>
        <Stat label="Inbound messages" value={formatNumber(c.inbound_messages)} hint="Customer messages received" />
        <Stat label="Resolved" value={formatNumber(c.resolved)} hint="Conversations marked resolved" />
        <Stat
          label="Average first response"
          value={formatMinutes(c.average_first_response_minutes)}
          hint="From a conversation's first inbound message in the period to the next message sent"
        />
        <Stat
          label="Average time to resolve"
          value={formatHours(c.average_resolution_hours)}
          hint="From conversation start to resolution, for conversations resolved in the period"
        />
      </MetricGroup>

      <ChannelBreakdown byChannel={c.inbound_by_channel} periodLabel={period} />

      <MetricGroup title="Escalations and SLAs" description={`Escalations raised in the ${period.toLowerCase()}`}>
        <Stat label="Escalations raised" value={formatNumber(e.created)} hint="By rules, automations or teammates" />
        <Stat label="Past SLA, still unresolved" value={formatNumber(e.missed_slas)} hint="Of those, SLA has passed and the conversation is not yet resolved" />
      </MetricGroup>

      <MetricGroup title="Assistant replies" description="Replies suggested by the assistant and their recorded outcomes, whether sent automatically or by a teammate.">
        <Stat label="Drafts created" value={formatNumber(d.created)} hint={`Suggested by the assistant, ${period.toLowerCase()}`} />
        <Stat label="Sent" value={formatNumber(d.sent)} hint="Submitted to a channel provider" />
        <Stat label="Rejected" value={formatNumber(d.rejected)} hint="Discarded by a teammate" />
        <Stat label="Edited, not yet sent" value={formatNumber(d.edited)} hint="Changed by a teammate and still awaiting a decision" />
        <Stat label="Send rate" value={formatPercent(d.send_rate_percent)} hint="Sent ÷ (sent + rejected)" />
      </MetricGroup>

      <MetricGroup title="Pipeline" description={period}>
        <Stat label="Leads created" value={formatNumber(l.created)} hint="New opportunities" />
        <Stat label="Won" value={formatNumber(l.won)} hint="Closed as won in the period" />
        <Stat label="Lost" value={formatNumber(l.lost)} hint="Closed as lost in the period" />
        <Stat label="Win rate" value={formatPercent(l.win_rate_percent)} hint="Won ÷ (won + lost)" />
      </MetricGroup>
    </>
  );
}
