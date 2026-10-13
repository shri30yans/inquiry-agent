import { describe, expect, it } from "vitest";
import { emptyWhatsAppTemplate, parseVariableCount, toWhatsAppTemplateInput, validateWhatsAppTemplate } from "./whatsAppTemplateForm";

const valid = { ...emptyWhatsAppTemplate("acc"), label: "Order update", provider_template_name: "order_update", body_parameter_count: "2" };

describe("validateWhatsAppTemplate", () => {
  it("accepts a template matching the server rules", () => {
    expect(validateWhatsAppTemplate(valid)).toEqual({});
  });

  it.each([
    ["provider_template_name", "Order-Update"],
    ["provider_template_name", "a".repeat(129)],
    ["language", "english"],
    ["language", "EN_us"],
    ["body_parameter_count", "21"],
    ["body_parameter_count", "1.5"],
    ["account_id", ""],
  ] as const)("rejects %s = %s", (field, value) => {
    expect(validateWhatsAppTemplate({ ...valid, [field]: value })[field]).toBeDefined();
  });

  it("accepts three-letter languages", () => {
    expect(validateWhatsAppTemplate({ ...valid, language: "fil_PH" })).toEqual({});
  });
});

describe("toWhatsAppTemplateInput", () => {
  it("trims text and converts the variable count", () => {
    expect(parseVariableCount("20")).toBe(20);
    expect(toWhatsAppTemplateInput({ ...valid, label: " Order update ", body_parameter_count: "3" })).toEqual({
      account_id: "acc",
      label: "Order update",
      provider_template_name: "order_update",
      language: "en_US",
      body_parameter_count: 3,
    });
  });
});
