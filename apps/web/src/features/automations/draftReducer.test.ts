import { describe, expect, it } from "vitest";
import { blankDefinition, changeActionType, createAction, nextKey, toDraftDefinition, type Definition } from "./definition";
import { canAddAction, canRemoveCondition, draftReducer, type AutomationDraft } from "./draftReducer";

const draft = (overrides: Partial<AutomationDraft["definition"]> = {}): AutomationDraft => ({
  name: "Rule",
  description: "",
  definition: { ...blankDefinition(["email"]), ...overrides },
});

describe("draftReducer", () => {
  it("keeps channels in canonical order when toggled", () => {
    const start = draft({ trigger: { type: "inbound_message", channels: ["whatsapp"] } });
    const next = draftReducer(start, { type: "toggleChannel", channel: "email" });
    expect(next.definition.trigger.channels).toEqual(["email", "whatsapp"]);
    expect(draftReducer(next, { type: "toggleChannel", channel: "whatsapp" }).definition.trigger.channels).toEqual(["email"]);
  });

  it("gives new conditions an unused key and stops at eight", () => {
    let state = draft();
    for (let index = 0; index < 10; index += 1) state = draftReducer(state, { type: "addCondition" });
    expect(state.definition.conditions).toHaveLength(8);
    state = draftReducer(state, { type: "removeCondition", key: "condition_2" });
    state = draftReducer(state, { type: "addCondition" });
    expect(state.definition.conditions.map((item) => item.key)).toContain("condition_2");
  });

  it("keeps the last condition while the otherwise branch depends on it", () => {
    let state = draftReducer(draft(), { type: "addCondition" });
    state = draftReducer(state, { type: "addAction", branch: "else" });
    expect(canRemoveCondition(state.definition)).toBe(false);
    const after = draftReducer(state, { type: "removeCondition", key: "condition_1" });
    expect(after.definition.conditions).toHaveLength(1);
  });

  it("only allows otherwise actions once there is a condition", () => {
    const state = draft();
    expect(canAddAction(state.definition, "else")).toBe(false);
    expect(draftReducer(state, { type: "addAction", branch: "else" }).definition.else_actions).toHaveLength(0);
  });

  it("keeps action keys unique across both branches", () => {
    let state = draftReducer(draft(), { type: "addCondition" });
    state = draftReducer(state, { type: "addAction", branch: "then" });
    state = draftReducer(state, { type: "addAction", branch: "else" });
    const keys = [...state.definition.actions, ...state.definition.else_actions].map((item) => item.key);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("never removes the only then action", () => {
    const state = draft();
    const key = state.definition.actions[0]?.key ?? "";
    expect(draftReducer(state, { type: "removeAction", branch: "then", key }).definition.actions).toHaveLength(1);
  });

  it("moves actions within a branch and ignores moves past the ends", () => {
    let state = draftReducer(draft(), { type: "addAction", branch: "then" });
    const [first, second] = state.definition.actions.map((item) => item.key);
    state = draftReducer(state, { type: "moveAction", branch: "then", key: second ?? "", offset: -1 });
    expect(state.definition.actions.map((item) => item.key)).toEqual([second, first]);
    expect(draftReducer(state, { type: "moveAction", branch: "then", key: second ?? "", offset: -1 })).toBe(state);
  });
});

describe("definition helpers", () => {
  it("fills missing lists from a server definition", () => {
    const server: Definition = { schema: "inbound.v1", trigger: { type: "inbound_message", channels: ["email"] }, match_mode: "all", conditions: null, actions: [createAction("create_lead", "then_action_1")] };
    const result = toDraftDefinition(server);
    expect(result.conditions).toEqual([]);
    expect(result.else_actions).toEqual([]);
  });

  it("keeps the key and teammate when the action type changes", () => {
    const changed = changeActionType({ key: "then_action_1", type: "assign_conversation", user_id: "u1" }, "create_lead");
    expect(changed).toEqual({ key: "then_action_1", type: "create_lead", title: "New opportunity", user_id: "u1" });
  });

  it("finds the first unused key", () => {
    expect(nextKey("then_action_", ["then_action_1", "then_action_3"])).toBe("then_action_2");
  });
});
