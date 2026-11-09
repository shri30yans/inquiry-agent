import { describe, expect, it, vi, type Mock } from "vitest";
import type { EmailChannelInput } from "@/features/channels/api";
import { runAutoReplySetup, SetupStepError, type SetupApi, type SetupProgress, type SetupStepId } from "./setup";
import { EMAIL_AUTORESPONDER } from "./starter";

const input: EmailChannelInput = { address: "support@example.com", name: "", email_setup: { inbox: { server: "imap.example.com", port: 993, username: "support@example.com" }, outbox: { server: "smtp.example.com", port: 587, username: "support@example.com" } }, email_credentials: { inbox: "pw", outbox: "pw" } };
const request = { email: () => input, agent: EMAIL_AUTORESPONDER };

function fakeMocks(overrides: Partial<Record<keyof SetupApi, Mock>> = {}) {
  return {
    linkEmail: vi.fn().mockResolvedValue({ id: "channel-1", status: "unverified" }),
    verify: vi.fn().mockResolvedValue({ status: "connected" }),
    createAgent: vi.fn().mockResolvedValue({ id: "agent-1", revision: 1 }),
    publishAgent: vi.fn().mockResolvedValue({}),
    createPolicy: vi.fn().mockResolvedValue({ id: "policy-1" }),
    assignPolicy: vi.fn().mockResolvedValue({}),
    ...overrides,
  };
}
const asApi = (mocks: ReturnType<typeof fakeMocks>): SetupApi => mocks;

describe("runAutoReplySetup", () => {
  it("connects both directions, publishes the Agent and assigns a safe_auto policy", async () => {
    const m = fakeMocks();
    const api = asApi(m);
    const progress: SetupProgress = {};
    const seen: Array<[SetupStepId, string]> = [];
    await runAutoReplySetup(api, request, progress, (step, state) => { seen.push([step, state]); });

    expect(m.linkEmail).toHaveBeenNthCalledWith(1, "inbox", undefined, input);
    expect(m.linkEmail).toHaveBeenNthCalledWith(2, "outbox", "channel-1", input);
    expect(m.publishAgent).toHaveBeenCalledWith("agent-1", 1);
    expect(m.createPolicy).toHaveBeenCalledWith(expect.objectContaining({ response_mode: "safe_auto", agent_id: "agent-1", handoff_message: EMAIL_AUTORESPONDER.handoff_message }));
    expect(m.assignPolicy).toHaveBeenCalledWith("channel-1", "policy-1");
    expect(seen.filter(([, state]) => state === "done").map(([step]) => step)).toEqual(["inbox", "outbox", "agent", "policy"]);
  });

  it("names the failing step and resumes there without recreating earlier work", async () => {
    const verify = vi.fn().mockResolvedValueOnce({}).mockRejectedValueOnce(new Error("email: invalid_credentials: bad login")).mockResolvedValue({});
    const m = fakeMocks({ verify });
    const api = asApi(m);
    const progress: SetupProgress = {};

    const failure = await runAutoReplySetup(api, request, progress, () => undefined).catch((error: unknown) => error);
    expect(failure).toBeInstanceOf(SetupStepError);
    expect((failure as SetupStepError).step).toBe("outbox");
    expect((failure as SetupStepError).message).toContain("invalid_credentials");
    expect(m.createAgent).not.toHaveBeenCalled();

    await runAutoReplySetup(api, request, progress, () => undefined);
    expect(m.linkEmail).toHaveBeenCalledTimes(3); // inbox once, outbox twice
    expect(m.createAgent).toHaveBeenCalledTimes(1);
    expect(m.createPolicy).toHaveBeenCalledTimes(1);
  });

  it("does not create a second Agent or policy when only the final assignment failed", async () => {
    const assignPolicy = vi.fn().mockRejectedValueOnce(new Error("boom")).mockResolvedValue({});
    const m = fakeMocks({ assignPolicy });
    const api = asApi(m);
    const progress: SetupProgress = {};
    await expect(runAutoReplySetup(api, request, progress, () => undefined)).rejects.toBeInstanceOf(SetupStepError);
    await runAutoReplySetup(api, request, progress, () => undefined);
    expect(m.createAgent).toHaveBeenCalledTimes(1);
    expect(m.publishAgent).toHaveBeenCalledTimes(1);
    expect(m.createPolicy).toHaveBeenCalledTimes(1);
    expect(assignPolicy).toHaveBeenCalledTimes(2);
  });
});
