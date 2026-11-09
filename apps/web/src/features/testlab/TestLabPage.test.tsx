import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { findRequest, mockApi } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import type { TestResult } from "./api";
import { TestLabPage } from "./TestLabPage";

const agent = { id: "a1", revision: 3, active_version: 2, name: "Support", instructions: "Help", safety_rules: "Be safe", configured: true };
const policy = (mode: string) => ({ id: "p1", revision: 1, known_answers: [], escalation_rule_ids: [], is_system_default: false, name: "Reply to every email", response_mode: mode, handoff_message: "A teammate will follow up.", agent_id: "a1", agent_name: "Support", configured: true });
const HOURS = "We are open Monday to Friday, 9 am to 5 pm.";

const sent: TestResult = {
  decision: "send", reason: "Every check passed, so this reply would be sent without a person.", intent: "answer", version: "draft", elapsed_ms: 2400,
  reply: `Hi there! Yes, Tuesday at 10 works. ${HOURS}`,
  segments: [
    { kind: "courtesy", text: "Hi there!", entry_id: "", quote: "", issues: [] },
    { kind: "fact", text: "Yes, Tuesday at 10 works, as we are open Monday to Friday, 9 am to 5 pm.", entry_id: "e1", quote: HOURS, issues: [] },
  ],
  sources: [
    { id: "e2", title: "Returns", version: 1, body: "Returns within 30 days.", cited: false },
    { id: "e1", title: "Opening hours", version: 3, body: `Our shop. ${HOURS} Closed on holidays.`, cited: true },
  ],
  checks: [
    { id: "quotes", label: "Every fact quotes your knowledge word for word", state: "pass", detail: "" },
    { id: "support", label: "A second check confirms each claim follows from its quote", state: "pass", detail: "" },
  ],
  hold: null, rationale: "The Opening hours entry answers this.", unanswered_questions: [],
  tool_evidence: [{ call_id: "t1", name: "knowledge_search", state: "requested" }, { call_id: "t1", name: "knowledge_search", state: "confirmed" }],
};

const held: TestResult = {
  ...sent, decision: "hold", reason: "A person would review this first: \"2\" is not in the quote or the customer's message.",
  hold: { code: "new_fact", detail: "\"2\" is not in the quote or the customer's message" },
  segments: [{ kind: "fact", text: "We reply within 2 hours.", entry_id: "e1", quote: HOURS, issues: ["\"2\" is not in the quote or the customer's message"] }],
  checks: [{ id: "new_facts", label: "No new numbers, links or addresses", state: "fail", detail: "\"2\" is not in the quote or the customer's message" }],
};

const handoff: TestResult = { ...sent, decision: "handoff", intent: "team_followup", reply: "A teammate will follow up.", reason: "The Agent passed this to your team.", segments: [], checks: [], sources: [], tool_evidence: [{ call_id: "h1", name: "handoff_to_human", state: "confirmed" }] };

function routes(result: TestResult, overrides: Record<string, unknown> = {}, mode = "safe_auto") {
  return {
    "GET /api/agents": { body: { agents: [agent], configured: true, can_manage: true } },
    "GET /api/handling-policies": { body: { policies: [policy(mode)], configured: true, can_manage: true } },
    "POST /api/agents/a1/test": { body: result },
    ...overrides,
  };
}

const open = (role?: "agent") => { renderRoute("/app/assistant/test", "/app/assistant/test", <TestLabPage />, role ? { role } : {}); };
const run = async () => { await userEvent.click(await screen.findByRole("button", { name: "Run test" })); };

describe("Test lab", () => {
  it("runs the scenario against the saved draft and shows the reply with numbered sources and checks", async () => {
    const requests = mockApi(routes(sent));
    open();
    await run();

    expect(await screen.findByText("Would be sent automatically")).toBeInTheDocument();
    expect(screen.getByText(/Yes, Tuesday at 10 works, as we are open/)).toBeInTheDocument();
    const sources = screen.getByRole("heading", { name: "Sources" }).closest("div")?.parentElement as HTMLElement;
    expect(within(sources).getByLabelText("Source 1")).toBeInTheDocument();
    expect(within(sources).getByText(HOURS).tagName).toBe("MARK");
    expect(within(sources).getByText("Retrieved, not used")).toBeInTheDocument();
    expect(screen.getByText("Every fact quotes your knowledge word for word", { exact: false })).toBeInTheDocument();
    expect(screen.getByText("Searched approved knowledge")).toBeInTheDocument();
    expect(findRequest(requests, "POST", "/api/agents/a1/test")?.body).toMatchObject({ version: "draft", channel: "email", message: "Hi! Is the shop open on Tuesday at 10?", earlier: [] });
  });

  it("explains a held reply and marks the segment that failed", async () => {
    mockApi(routes(held));
    open();
    await run();

    expect(await screen.findByText("Held for review")).toBeInTheDocument();
    expect(screen.getByText("Proposed reply (not sent)")).toBeInTheDocument();
    expect(screen.getAllByText(/"2" is not in the quote/).length).toBeGreaterThan(0);
    expect(screen.getByText(/\(failed a check:/)).toBeInTheDocument();
  });

  it("shows a handoff as the policy's fixed message", async () => {
    mockApi(routes(handoff));
    open();
    await run();
    expect(await screen.findByText("Handed to your team")).toBeInTheDocument();
    expect(screen.getByText("A teammate will follow up.")).toBeInTheDocument();
    expect(screen.getByText(/fixed handoff message from the reply policy/)).toBeInTheDocument();
    expect(screen.getByText("Handed the conversation to a person")).toBeInTheDocument();
  });

  it("does not call a passing reply sent when the policy only drafts", async () => {
    mockApi(routes(sent, {}, "draft_only"));
    open();
    await run();
    expect(await screen.findByText(/keeps drafts for your team/)).toBeInTheDocument();
    expect(screen.queryByText("Would be sent automatically")).not.toBeInTheDocument();
  });

  it("loads an example scenario with its hint, and sends earlier messages with the run", async () => {
    const requests = mockApi(routes(sent));
    open();
    await userEvent.click(await screen.findByRole("button", { name: "Follow-up" }));
    expect(screen.getByText(/The agent sees the earlier messages/)).toBeInTheDocument();
    expect(screen.getByLabelText("Customer message")).toHaveValue("And how long does that usually take?");
    expect(screen.getByLabelText(/Customer · message 1/)).toHaveValue("Do you ship to Canada?");
    await userEvent.click(screen.getByRole("button", { name: "Customer message" }));
    await userEvent.type(screen.getByLabelText(/Customer · message 3/), "Also to Mexico?");
    await run();
    await screen.findByText("Would be sent automatically");
    const body = findRequest(requests, "POST", "/api/agents/a1/test")?.body as { earlier: unknown[] };
    expect(body.earlier).toEqual([
      { role: "user", content: "Do you ship to Canada?" },
      { role: "assistant", content: "Yes, we ship to Canada." },
      { role: "user", content: "Also to Mexico?" },
    ]);
  });

  it("lets a builder test the live version only when one is published", async () => {
    mockApi(routes(sent, { "GET /api/agents": { body: { agents: [{ ...agent, active_version: 0 }], configured: true, can_manage: true } } }));
    open();
    expect(await screen.findByRole("radio", { name: "Live version" })).toBeDisabled();
    expect(screen.getByRole("radio", { name: "Saved draft" })).toBeChecked();
  });

  it("sends the live version when chosen", async () => {
    const requests = mockApi(routes({ ...sent, version: "live" }));
    open();
    await userEvent.click(await screen.findByRole("radio", { name: /Live version/ }));
    await run();
    await screen.findByText("Would be sent automatically");
    expect(findRequest(requests, "POST", "/api/agents/a1/test")?.body).toMatchObject({ version: "live" });
  });

  it("keeps earlier runs so results can be compared", async () => {
    mockApi(routes(sent));
    open();
    await run();
    await screen.findByText("Would be sent automatically");
    const history = screen.getByRole("navigation", { name: "Runs in this session" });
    expect(within(history).getByText("Hi! Is the shop open on Tuesday at 10?")).toBeInTheDocument();
  });

  it("reports a failed run and stays usable", async () => {
    mockApi(routes(sent, { "POST /api/agents/a1/test": { status: 503, body: { error: "AI testing is unavailable because no model is configured" } } }));
    open();
    await run();
    expect(await screen.findByText("The test could not run")).toBeInTheDocument();
    expect(screen.getByText(/no model is configured/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run test" })).toBeEnabled();
  });

  it("is limited to owners and admins", async () => {
    mockApi(routes(sent));
    open("agent");
    expect(await screen.findByText("Only account owners and admins can test agents.")).toBeInTheDocument();
  });

  it("explains when no model is configured", async () => {
    mockApi(routes(sent, { "GET /api/agents": { body: { agents: [agent], configured: false, can_manage: true } } }));
    open();
    expect(await screen.findByText("No model is configured")).toBeInTheDocument();
  });

  it("warns when no reply policy uses the agent", async () => {
    mockApi(routes(sent, { "GET /api/handling-policies": { body: { policies: [], configured: true, can_manage: true } } }));
    open();
    expect(await screen.findByText("No reply policy uses this agent yet")).toBeInTheDocument();
  });
});
