import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import { AutoReplySetupPage } from "./AutoReplySetupPage";

const CHANNEL = "44444444-4444-4444-8444-444444444444";

function workingApi() {
  return mockApi({
    "POST /api/channels": () => ({ status: 201, body: { id: CHANNEL, status: "unverified" } }),
    [`PATCH /api/channels/${CHANNEL}`]: () => ({ body: { id: CHANNEL, status: "unverified" } }),
    [`POST /api/channels/${CHANNEL}/verify`]: ({ url }) => ({ body: { status: "connected", part: url.searchParams.get("part") } }),
    "POST /api/agents": () => ({ status: 201, body: { id: "agent-1", revision: 1 } }),
    "POST /api/agents/agent-1/publish": () => ({ body: { version: 1, message: "ok" } }),
    "POST /api/handling-policies": () => ({ status: 201, body: { id: "policy-1" } }),
    [`PUT /api/channels/${CHANNEL}/handling-policy`]: () => ({ body: {} }),
  });
}

describe("AutoReplySetupPage", () => {
  it("fills Gmail's servers from the address and turns on safe automatic replies", async () => {
    const requests = workingApi();
    renderInWorkspace(<AutoReplySetupPage />, { path: "setup/email" });

    await userEvent.type(screen.getByLabelText("Email address"), "owner@gmail.com");
    expect(await screen.findByText(/Gmail detected/)).toBeInTheDocument();
    expect(screen.queryByLabelText("Incoming server (IMAP)")).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("App password"), "abcdabcdabcdabcd");
    await userEvent.click(screen.getByRole("button", { name: "Turn on automatic replies" }));

    expect(await screen.findByRole("heading", { name: "Automatic replies are on" })).toBeInTheDocument();
    const policy = requests.find((r) => r.method === "POST" && r.url.pathname === "/api/handling-policies");
    expect(policy?.body).toMatchObject({ response_mode: "safe_auto", agent_id: "agent-1" });
    const inbox = requests.find((r) => r.method === "POST" && r.url.pathname === "/api/channels");
    expect(inbox?.body).toMatchObject({ channel: "email", address: "owner@gmail.com", email_setup: { inbox: { server: "imap.gmail.com", port: 993 }, outbox: { server: "smtp.gmail.com", port: 587 } } });
  });

  it("asks for the mail servers when the provider is unknown and validates before calling the API", async () => {
    const requests = workingApi();
    renderInWorkspace(<AutoReplySetupPage />, { path: "setup/email" });

    await userEvent.type(screen.getByLabelText("Email address"), "hello@small-shop.example");
    expect(screen.getByLabelText("Incoming server (IMAP)")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Turn on automatic replies" }));

    expect(await screen.findByText("Enter the mail server host name.")).toBeInTheDocument();
    expect(screen.getByText("Enter the password or app password for this mailbox.")).toBeInTheDocument();
    expect(requests.some((r) => r.method === "POST")).toBe(false);
  });

  it("keeps the form and offers a retry when the mailbox cannot be verified", async () => {
    mockApi({
      "POST /api/channels": () => ({ status: 201, body: { id: CHANNEL, status: "unverified" } }),
      [`POST /api/channels/${CHANNEL}/verify`]: () => ({ status: 422, body: { error: "email: invalid_credentials: login rejected" } }),
    });
    renderInWorkspace(<AutoReplySetupPage />, { path: "setup/email" });

    await userEvent.type(screen.getByLabelText("Email address"), "owner@gmail.com");
    await userEvent.type(screen.getByLabelText("App password"), "wrong");
    await userEvent.click(screen.getByRole("button", { name: "Turn on automatic replies" }));

    expect(await screen.findByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.getByLabelText("Email address")).toHaveValue("owner@gmail.com");
  });

  it("is limited to owners and admins", () => {
    mockApi({});
    renderInWorkspace(<AutoReplySetupPage />, { path: "setup/email", role: "agent" });
    expect(screen.getByText("Only account admins and owners can turn on automatic replies.")).toBeInTheDocument();
  });
});
