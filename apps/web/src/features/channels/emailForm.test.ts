import { describe, expect, it } from "vitest";
import { emailDraftFrom, parsePort, toEmailInput, validateDirection } from "./emailForm";
import { emailChannel } from "./fixtures";

describe("emailDraftFrom", () => {
  it("starts a new account with the conventional ports", () => {
    const draft = emailDraftFrom(undefined);
    expect(draft.inbox.port).toBe("993");
    expect(draft.outbox.port).toBe("587");
  });

  it("prefills saved settings but never a password", () => {
    const draft = emailDraftFrom(emailChannel());
    expect(draft.address).toBe("support@example.com");
    expect(draft.inbox).toEqual({ server: "imap.example.com", port: "993", username: "support@example.com", password: "" });
  });
});

describe("parsePort", () => {
  it.each([["993", 993], ["65535", 65535], ["0", null], ["70000", null], ["9a", null], ["", null]])("%s → %s", (value, port) => {
    expect(parsePort(value)).toBe(port);
  });
});

describe("validateDirection", () => {
  const valid = { ...emailDraftFrom(emailChannel()), inbox: { server: "imap.example.com", port: "993", username: "", password: "secret" } };

  it("accepts a complete direction", () => {
    expect(validateDirection(valid, "inbox", true)).toEqual({});
  });

  it("requires a password only when nothing is saved", () => {
    const blank = { ...valid, inbox: { ...valid.inbox, password: "" } };
    expect(validateDirection(blank, "inbox", true).password).toBeDefined();
    expect(validateDirection(blank, "inbox", false)).toEqual({});
  });

  it("reports address, server and port problems", () => {
    const broken = { ...valid, address: "support", inbox: { ...valid.inbox, server: " ", port: "99999" } };
    expect(Object.keys(validateDirection(broken, "inbox", false)).sort()).toEqual(["address", "port", "server"]);
  });
});

describe("toEmailInput", () => {
  it("sends only the linked direction's password and defaults the username to the address", () => {
    const draft = {
      ...emailDraftFrom(undefined),
      address: " support@example.com ",
      inbox: { server: "imap.example.com", port: "993", username: "", password: "in" },
      outbox: { server: "smtp.example.com", port: "587", username: "", password: "out" },
    };
    const input = toEmailInput(draft, "outbox");
    expect(input.email_credentials).toEqual({ inbox: "", outbox: "out" });
    expect(input.email_setup.outbox).toEqual({ server: "smtp.example.com", port: 587, username: "support@example.com" });
    expect(input.address).toBe("support@example.com");
  });
});
