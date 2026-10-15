import { describe, expect, it } from "vitest";
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi } from "@/test/mockApi";
import { renderInWorkspace } from "@/test/render";
import { AssistantSettings } from "./AssistantSettings";

const defaults = {
  email_reply_mode: "off",
  whatsapp_reply_mode: "draft_only",
  website_reply_mode: "off",
  email_handoff_message: "I’m checking with our team and will get back to you.",
  whatsapp_handoff_message: "I’m checking with our team and will get back to you.",
  website_handoff_message: "I’m checking with our team and will get back to you.",
  email_instructions: "",
  whatsapp_instructions: "",
  website_instructions: "",
  configured: true,
  can_manage: true,
};

describe("AssistantSettings", () => {
  it("saves independent channel behavior, handoff text, and guidance", async () => {
    const requests = mockApi({
      "GET /api/assistant": () => ({ body: defaults }),
      "POST /api/assistant": ({ body }) => ({ body: { ...(body as object), configured: true } }),
    });
    renderInWorkspace(<AssistantSettings />);

    const email = await screen.findByRole("group", { name: "Email" });
    const whatsapp = screen.getByRole("group", { name: "WhatsApp" });
    const website = screen.getByRole("group", { name: "Website API" });
    const modeFields = screen.getAllByLabelText("Reply behavior");
    expect(modeFields).toHaveLength(3);
    expect(modeFields[0]).toHaveValue("off");
    expect(modeFields[1]).toHaveValue("draft_only");
    expect(modeFields[2]).toHaveValue("off");
    expect(within(email).queryByLabelText("Email handoff message")).not.toBeInTheDocument();
    expect(within(website).queryByLabelText("Website handoff message")).not.toBeInTheDocument();

    await userEvent.selectOptions(within(email).getByLabelText("Reply behavior"), "safe_auto");
    expect(within(email).getByLabelText("Email handoff message")).toHaveValue(defaults.email_handoff_message);
    expect(within(whatsapp).queryByLabelText("WhatsApp handoff message")).not.toBeInTheDocument();
    await userEvent.clear(within(email).getByLabelText("Email handoff message"));
    await userEvent.type(within(email).getByLabelText("Email handoff message"), "I’ll check that for you.");
    await userEvent.type(within(email).getByLabelText("Email assistant guidance"), "We sell bikes.");
    await userEvent.click(screen.getByRole("button", { name: "Save settings" }));

    expect(await screen.findByText("Assistant settings saved")).toBeInTheDocument();
    expect(requests.find((request) => request.method === "POST")?.body).toEqual({
      email_reply_mode: "safe_auto",
      whatsapp_reply_mode: "draft_only",
      website_reply_mode: "off",
      email_handoff_message: "I’ll check that for you.",
      whatsapp_handoff_message: defaults.whatsapp_handoff_message,
      website_handoff_message: defaults.website_handoff_message,
      email_instructions: "We sell bikes.",
      whatsapp_instructions: "",
      website_instructions: "",
    });
    expect(screen.getByRole("button", { name: "Save settings" })).toBeDisabled();
  });

  it("requires a handoff message when safe automatic replies are selected", async () => {
    mockApi({ "GET /api/assistant": () => ({ body: defaults }) });
    renderInWorkspace(<AssistantSettings />);

    const email = await screen.findByRole("group", { name: "Email" });
    await userEvent.selectOptions(within(email).getByLabelText("Reply behavior"), "safe_auto");
    await userEvent.clear(within(email).getByLabelText("Email handoff message"));

    expect(await screen.findByText("Enter a handoff message.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save settings" })).toBeDisabled();
  });

  it("keeps settings read-only and explains when reply generation is unavailable", async () => {
    mockApi({
      "GET /api/assistant": () => ({
        body: {
          ...defaults,
          email_reply_mode: "off",
          whatsapp_reply_mode: "off",
          configured: false,
          can_manage: false,
        },
      }),
    });
    renderInWorkspace(<AssistantSettings />, { role: "agent" });

    expect(await screen.findByText(/OPENAI_API_KEY/)).toBeInTheDocument();
    const modeFields = screen.getAllByLabelText("Reply behavior");
    for (const field of modeFields) {
      expect(field).toBeDisabled();
      expect(within(field).getByRole("option", { name: "Draft replies for review" })).toBeDisabled();
      expect(within(field).getByRole("option", { name: "Send safe replies automatically" })).toBeDisabled();
    }
    expect(screen.getByLabelText("Email assistant guidance")).toHaveAttribute("readonly");
    expect(screen.getByLabelText("WhatsApp assistant guidance")).toHaveAttribute("readonly");
    expect(screen.getByLabelText("Website assistant guidance")).toHaveAttribute("readonly");
    expect(screen.queryByRole("button", { name: "Save settings" })).not.toBeInTheDocument();
  });

  it("saves website reply behavior and guidance independently", async () => {
    const requests = mockApi({
      "GET /api/assistant": () => ({ body: defaults }),
      "POST /api/assistant": ({ body }) => ({ body: { ...(body as object), configured: true } }),
    });
    renderInWorkspace(<AssistantSettings />);

    const website = await screen.findByRole("group", { name: "Website API" });
    await userEvent.selectOptions(within(website).getByLabelText("Reply behavior"), "safe_auto");
    await userEvent.clear(within(website).getByLabelText("Website handoff message"));
    await userEvent.type(within(website).getByLabelText("Website handoff message"), "A teammate will follow up.");
    await userEvent.type(within(website).getByLabelText("Website assistant guidance"), "Use a concise friendly tone.");
    await userEvent.click(screen.getByRole("button", { name: "Save settings" }));

    expect(await screen.findByText("Assistant settings saved")).toBeInTheDocument();
    expect(requests.find((request) => request.method === "POST")?.body).toMatchObject({
      website_reply_mode: "safe_auto",
      website_handoff_message: "A teammate will follow up.",
      website_instructions: "Use a concise friendly tone.",
    });
  });
});
