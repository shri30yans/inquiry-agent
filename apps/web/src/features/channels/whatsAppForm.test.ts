import { describe, expect, it } from "vitest";
import { whatsAppChannel } from "./fixtures";
import { toWhatsAppInput, validateWhatsApp, whatsAppDraftFrom } from "./whatsAppForm";

describe("whatsAppForm", () => {
  it("prefills settings but never the token", () => {
    expect(whatsAppDraftFrom(whatsAppChannel())).toEqual({
      address: "+14155552671",
      name: "Sales",
      phoneNumberId: "1234567890",
      wabaId: "987",
      accessToken: "",
    });
  });

  it("requires the token only for a new connection", () => {
    const draft = whatsAppDraftFrom(whatsAppChannel());
    expect(validateWhatsApp(draft, true).accessToken).toBeDefined();
    expect(validateWhatsApp(draft, false)).toEqual({});
  });

  it("requires a numeric phone number id", () => {
    const draft = { ...whatsAppDraftFrom(undefined), address: "+1", phoneNumberId: "abc", accessToken: "t" };
    expect(Object.keys(validateWhatsApp(draft, true))).toEqual(["phoneNumberId"]);
  });

  it("keeps settings the form does not edit", () => {
    const channel = whatsAppChannel();
    const input = toWhatsAppInput({ ...whatsAppDraftFrom(channel), phoneNumberId: " 555 " }, channel);
    expect(input.settings).toEqual({ phone_number_id: "555", waba_id: "987", api_version: "v26.0" });
    expect(input.credentials).toEqual({ whatsapp_access_token: "" });
  });
});
