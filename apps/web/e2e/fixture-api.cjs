const now = "2026-10-17T08:00:00.000Z";
const workspace = { id: "review-account", name: "Northstar Studio", role: "owner" };
const session = {
  user: { id: "review-user", name: "Alex Morgan", email: "alex@example.test" },
  account: workspace,
  workspaces: [workspace],
};

const conversations = [
  { id: "review-conversation", channel: "website", subject: "Question about your team plan", status: "open", unread_count: 1, last_message_at: now, preview: "Could you tell me what is included?", contact_name: "Jordan Lee", contact_address: "jordan@example.test", assignee_user_id: "review-user", assignee_name: "Alex Morgan", priority: "normal", unread: true, reopened: false },
  { id: "review-conversation-2", channel: "email", subject: "Need help choosing a plan", status: "waiting_customer", unread_count: 0, last_message_at: now, preview: "Thanks, I will review this today.", contact_name: "Taylor Kim", contact_address: "taylor@example.test", assignee_user_id: null, assignee_name: "", priority: "high", unread: false, reopened: false },
];
const channels = [{ id: "review-website", channel: "website", provider: "website", status: "active", name: "Website chat", address: "northstar.example", capabilities: {}, created_at: now, inbox_status: "connected", outbox_status: "connected", handling_policy_id: "review-policy", handling_policy_name: "Helpful first", handling_response_mode: "draft_only", handling_agent_id: "review-agent", handling_agent_name: "Northstar assistant", settings: { allowed_origins: ["https://northstar.example"], widget: { launcher_label: "Chat with us", title: "Northstar support", greeting: "Hi there. How can we help?", color: "#315b83", secondary_color: "#287c72", roundness: "rounded", send_icon: "arrow-up" } } }];
const agent = { id: "review-agent", name: "Northstar assistant", instructions: "Answer from approved knowledge and ask a teammate when a question needs judgment.", safety_rules: "Never ask for passwords or payment details.", revision: 3, active_version: 2, configured: true };
const policy = { id: "review-policy", name: "Helpful first", response_mode: "draft_only", handoff_message: "A teammate will follow up shortly.", agent_id: "review-agent", agent_name: agent.name, known_answers: [{ name: "Business hours", phrases: ["When are you open?"], reply: "Our team is available Monday through Friday." }], escalation_rule_ids: [], revision: 2, configured: true, is_system_default: false };
const member = { id: "review-user", display_name: "Alex Morgan", email: "alex@example.test", role: "owner" };
const contact = { id: "review-contact", display_name: "Jordan Lee", company: "Northstar Studio", notes: "", tags: ["team-plan"], custom_fields: {}, lifecycle_stage: "qualified", identities: [{ kind: "email", value: "jordan@example.test", channel: "website", verified_by: "user" }], conversations: [{ id: "review-conversation", channel: "website", subject: "Question about your team plan", status: "open", last_message_at: now, preview: "Could you tell me what is included?" }], created_at: now, updated_at: now, can_manage: true };

const detail = {
  id: conversations[0].id, account_id: workspace.id, channel: "website", whatsapp_service_window_open: false,
  subject: conversations[0].subject, status: "open", priority: "normal", reopened: false, unread_count: 1,
  human_takeover: true, assignee_user_id: member.user_id, assignee_name: member.name, escalation_reason: "",
  escalation_due_at: null, contact: { id: contact.id, display_name: contact.display_name, company: contact.company },
  messages: [
    { id: "review-message-1", direction: "inbound", channel: "website", from_name: "Jordan Lee", from: contact.email, to: null, subject: "", body_text: "Could you tell me what is included in your team plan?", body_html: null, template_name: null, delivery_status: null, reconcile_required: false, attachments: null, sent_at: now, ai_generated: false },
    { id: "review-message-2", direction: "outbound", channel: "website", from_name: "Alex Morgan", from: "support@northstar.example", to: [contact.email], subject: "", body_text: "It includes shared conversations, approved knowledge, and a clear handoff to your team.", body_html: null, template_name: null, delivery_status: "delivered", reconcile_required: false, attachments: null, sent_at: now, ai_generated: false },
  ], drafts: [], activity: [],
};

function json(status, body) {
  return { status, contentType: "application/json", body: JSON.stringify(body) };
}

const HOURS = "Our shop is open Monday to Friday, 9 am to 5 pm.";
const labSources = [
  { id: "hours", title: "Opening hours", version: 3, body: `We are a small team. ${HOURS} We are closed on public holidays.`, cited: true },
  { id: "returns", title: "Returns", version: 2, body: "You can return any item within 30 days for a full refund.", cited: false },
];
const labTools = [{ call_id: "t1", name: "knowledge_search", state: "requested" }, { call_id: "t1", name: "knowledge_search", state: "confirmed" }];
const labBase = { intent: "answer", version: "draft", elapsed_ms: 2800, sources: labSources, hold: null, unanswered_questions: [], tool_evidence: labTools, rationale: "The Opening hours entry answers whether the shop is open on a Tuesday morning." };
const passing = [
  { id: "form", label: "The reply is well formed", state: "pass", detail: "" },
  { id: "quotes", label: "Every fact quotes your knowledge word for word", state: "pass", detail: "" },
  { id: "new_facts", label: "No new numbers, links or addresses", state: "pass", detail: "" },
  { id: "promises", label: "No promises and no requests for secrets", state: "pass", detail: "" },
  { id: "complete", label: "It answers the whole question", state: "pass", detail: "" },
  { id: "support", label: "A second check confirms each claim follows from its quote", state: "pass", detail: "" },
];
// The lab fixture answers by keyword so one stub shows all three outcomes.
function labResult(message) {
  if (/lawyer|sue|legal/i.test(message)) {
    return { ...labBase, decision: "handoff", intent: "team_followup", reply: "A teammate will follow up shortly.", reason: "The Agent passed this to your team. The policy's handoff message would be sent and the conversation escalated.", segments: [], sources: [], checks: [], tool_evidence: [{ call_id: "h1", name: "handoff_to_human", state: "confirmed" }], rationale: "The customer threatens legal action, which always goes to a person." };
  }
  if (/fast|quickly|how long/i.test(message)) {
    const fact = "Quotes need a product and quantity, and we usually reply within 2 hours.";
    const issue = "\"2\" is not in the quote or the customer's message";
    return { ...labBase, decision: "hold", hold: { code: "new_fact", detail: issue }, reason: `A person would review this first: ${issue}.`,
      reply: `Thanks for asking! ${fact}`,
      segments: [{ kind: "courtesy", text: "Thanks for asking!", entry_id: "", quote: "", issues: [] }, { kind: "fact", text: fact, entry_id: "hours", quote: "Our shop is open Monday to Friday, 9 am to 5 pm.", issues: [issue] }],
      checks: passing.map((check) => (check.id === "new_facts" ? { ...check, state: "fail", detail: issue } : check.id === "support" ? { ...check, state: "skipped", detail: "Not run because an earlier check failed." } : check)) };
  }
  const fact = "Yes, Tuesday at 10 works, since we are open Monday to Friday from 9 am to 5 pm.";
  return { ...labBase, decision: "send", reason: "Every check passed, so this reply would be sent without a person.", reply: `Hi there! ${fact} See you soon!`,
    segments: [{ kind: "courtesy", text: "Hi there!", entry_id: "", quote: "", issues: [] }, { kind: "fact", text: fact, entry_id: "hours", quote: "Our shop is open Monday to Friday, 9 am to 5 pm.", issues: [] }, { kind: "courtesy", text: "See you soon!", entry_id: "", quote: "", issues: [] }], checks: passing };
}

function fixture(method, path, request) {
  if (path === "/account/session") return json(200, session);
  if (path.startsWith("/presence")) {
    if (method === "GET") return json(200, [{ user_id: "review-user", display_name: "Alex Morgan", email: "alex@example.test", role: "owner", status: "available", available: true, last_seen_at: now }]);
    return { status: 204, contentType: "application/json", body: "" };
  }
  if (path === "/analytics") return json(200, { period_days: 30, conversations: { active: 18, open: 7, needs_attention: 2, unassigned: 1, inbound_messages: 68, inbound_by_channel: { website: 48, email: 20 }, resolved: 31, average_first_response_minutes: 6, average_resolution_hours: 4.2 }, escalations: { created: 5, missed_slas: 1 }, drafts: { created: 42, sent: 31, edited: 8, rejected: 3, send_rate_percent: 74 }, leads: { created: 13, won: 4, lost: 2, win_rate_percent: 67 }, handled_by: { known_answer: 9, agent: 21, teammate: 14, handed_off: 6, no_reply: 3 }, handoffs: { count: 6, median_reply_minutes: 11 }, knowledge_gaps: { open: 4, resolved: 7 }, outbound: { confirmed: 12, failed: 1, dead: 0 }, contact_capture: { shown: 10, answered: 6, skipped: 3 }, follow_up: { completed: 5, missed: 1 }, channel_health: [{ channel: "website", last_inbound_at: now, failed_or_unknown: 0 }, { channel: "email", last_inbound_at: now, failed_or_unknown: 1 }] });
  if (/^\/conversations\/[^/]+\/website-email(?:\?.*)?$/.test(path) && method === "GET") return json(200, { receipt: null });
  if (path === "/conversations" && method === "GET") return json(200, conversations);
  if (/^\/conversations\/review-conversation(?:\?.*)?$/.test(path) && method === "GET") return json(200, detail);
  if (method === "POST" && /^\/agents\/review-agent\/test(?:\?.*)?$/.test(path)) return json(200, labResult(JSON.parse(request.postData() ?? "{}").message ?? ""));
  if (path === "/agents") return json(200, { agents: [agent], configured: true, can_manage: true });
  if (path === "/agents/review-agent/versions") return json(200, { versions: [{ version: 2, name: agent.name, instructions: agent.instructions, safety_rules: agent.safety_rules, knowledge_versions: [], author: member.display_name, published_at: now, active: true }] });
  if (path === "/handling-policies") return json(200, { policies: [policy], configured: true, can_manage: true });
  if (path === "/channels") return json(200, channels);
  if (path === "/channels/review-website/website-diagnostics") return json(200, { last_seen_origin: "https://northstar.example", last_seen_at: now, recent_failures: 0 });
  if (path === "/knowledge") return json(200, { items: [{ id: "review-knowledge", series_id: "review-knowledge", version: 1, supersedes_id: null, kind: "faq", title: "Team plan overview", body: "The team plan includes shared conversations and knowledge-led answers.", source_label: "Product guide", source_url: "https://northstar.example/guide", tags: ["plans"], status: "published", approved_by: member.id, approved_at: now, expires_at: null, review_by: null, created_at: now, updated_at: now }], can_manage: true });
  if (path === "/knowledge/unanswered") return json(200, { items: [] });
  if (path === "/workflows") return json(200, { items: [], can_manage: true, has_more: false });
  if (path === "/workflows/review-workflow/runs") return json(200, { items: [] });
  if (path === "/escalations") return json(200, []);
  if (path === "/escalation-rules") return json(200, []);
  if (path === "/team") return json(200, { members: [member], invite_links: [], can_manage: true });
  if (path === "/members") return json(200, [member]);
  if (path === "/invite-links") return json(200, { items: [] });
  if (path === "/contacts") return json(200, { items: [{ id: contact.id, display_name: contact.display_name, company: contact.company, notes: contact.notes, tags: contact.tags, custom_fields: contact.custom_fields, lifecycle_stage: contact.lifecycle_stage, conversation_count: 1, last_active_at: now, updated_at: now }], can_manage: true, has_more: false });
  if (path === "/contact-field-definitions") return json(200, { items: [] });
  if (path === "/contacts/review-contact") return json(200, contact);
  if (path === "/contacts/review-contact/timeline") return json(200, { items: [] });
  if (path === "/leads") return json(200, { items: [{ id: "review-lead", title: "Team plan inquiry", contact_name: contact.display_name, contact_email: contact.email, company: contact.company, value_minor: 240000, currency: "USD", stage: "qualified", owner_user_id: member.user_id, owner_name: member.name, conversation_id: conversations[0].id, conversation_subject: conversations[0].subject, next_step: "Send plan details", follow_up_at: now, loss_reason: "", created_at: now, updated_at: now }], has_more: false });
  if (path === "/saved-views") return json(200, { items: [], can_share: true });
  if (path === "/email-reply-templates") return json(200, [{ id: "review-reply", label: "Plan details", subject: "Your plan question", body_text: "Here is a quick overview of the team plan." }]);
  if (path === "/templates") return json(200, []);
  if (path === "/notifications") return json(200, []);
  if (path === "/workspace-health") return json(200, { failed_automation_runs: [], uncertain_replies: [], mailbox_sync_problems: [], drafts_not_generated: 0 });
  if (method !== "GET") return json(200, { ok: true });
  return json(404, { error: `No browser review fixture for ${method} ${path}` });
}

async function installFixtures(context) {
  const missingFixtures = [];
  await context.route("**/auth/v1/user**", (route) => route.fulfill(json(200, { id: "review-user", aud: "authenticated", role: "authenticated", email: "alex@example.test", user_metadata: { name: "Alex Morgan" }, app_metadata: { provider: "email", providers: ["email"] }, created_at: now })));
  await context.route("**/api/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (!url.pathname.startsWith("/api/")) return route.continue();
    const response = fixture(request.method(), url.pathname.replace(/^\/api/, ""), request);
    if (response.status === 404) missingFixtures.push(`${request.method()} ${url.pathname}`);
    await route.fulfill(response);
  });
  return { missingFixtures };
}

module.exports = { installFixtures };
