import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiContractError, ApiError, apiUrl, inWorkspace, request, requestBlob, requestValidated } from "./client";

const auth = vi.hoisted(() => ({ getSession: vi.fn() }));

vi.mock("@/shared/api/supabase", () => ({ supabase: { auth } }));

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

beforeEach(() => {
  auth.getSession.mockResolvedValue({ data: { session: null }, error: null });
});

describe("apiUrl", () => {
  it("omits empty query values", () => {
    expect(apiUrl("/leads", { org: "w1", q: "", stage: undefined, page: 2 })).toBe("/api/leads?org=w1&page=2");
  });
});

describe("inWorkspace", () => {
  it("adds the workspace scope", () => {
    expect(inWorkspace("w1", { q: "a" })).toEqual({ q: "a", org: "w1" });
  });
});

describe("request", () => {
  it.each([null, { user: { id: "other-person" }, access_token: "other-token" }])("blocks identity-bound commands when token capture finds another user", async (session) => {
    auth.getSession.mockResolvedValue({ data: { session }, error: null });
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    await expect(request("/invitations/accept", {
      method: "POST", body: { token: "invite" }, expectedUserId: "intended-person",
    })).rejects.toMatchObject({ status: 409 });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("uses the captured token belonging to the expected identity", async () => {
    auth.getSession.mockResolvedValue({ data: { session: { user: { id: "person" }, access_token: "person-token" } } });
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, {}));
    vi.stubGlobal("fetch", fetchMock);

    await request("/account/session", { method: "POST", body: {}, expectedUserId: "person" });
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.headers).toMatchObject({ Authorization: "Bearer person-token" });
  });

  it("sends JSON and returns the parsed body", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, { id: "1" }));
    vi.stubGlobal("fetch", fetchMock);

    const result = await request<{ id: string }>("/leads", { method: "POST", body: { title: "A" }, query: { org: "w1" } });

    expect(result).toEqual({ id: "1" });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/leads?org=w1");
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify({ title: "A" }));
    expect(init.headers).toMatchObject({ "Content-Type": "application/json" });
  });

  it("validates successful JSON before returning it", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse(200, { id: "1" })));

    await expect(requestValidated("/leads", (value) => {
      if (typeof value !== "object" || value === null || !("id" in value) || typeof value.id !== "string") {
        throw new Error("id is required");
      }
      return { id: value.id };
    })).resolves.toEqual({ id: "1" });
  });

  it("raises a contract error when successful JSON fails validation", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse(200, {})));

    await expect(requestValidated("/analytics", (value) => {
      if (typeof value !== "object" || value === null || !("handled_by" in value)) {
        throw new Error("handled_by is required");
      }
      return value;
    })).rejects.toMatchObject({
      name: "ApiContractError",
      message: "The server returned an invalid response for /analytics.",
      path: "/analytics",
    } satisfies Partial<ApiContractError>);
  });

  it("passes FormData through without a JSON content type", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(201, { id: "a" }));
    vi.stubGlobal("fetch", fetchMock);
    const form = new FormData();

    await request("/upload", { method: "POST", body: form });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.body).toBe(form);
    expect(init.headers).not.toHaveProperty("Content-Type");
  });

  it("raises the server's error message with its status", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse(409, { error: "already in use" })));

    const failure = request("/signup", { method: "POST", body: {} });

    await expect(failure).rejects.toEqual(new ApiError(409, "already in use"));
  });

  it("explains server failures that carry no JSON body", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("bad gateway", { status: 502 })));

    await expect(request("/me")).rejects.toMatchObject({ status: 502, message: expect.stringContaining("server") as unknown });
  });

  it("downloads binary data with the bearer token in the header, never the URL", async () => {
    auth.getSession.mockResolvedValue({ data: { session: { access_token: "private-token" } }, error: null });
    const fetchMock = vi.fn().mockResolvedValue(new Response("attachment bytes", { status: 200, headers: { "Content-Type": "application/pdf" } }));
    vi.stubGlobal("fetch", fetchMock);

    const blob = await requestBlob("/attachments/file-1", { query: { org: "workspace-1" } });

    expect(await blob.text()).toBe("attachment bytes");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/attachments/file-1?org=workspace-1");
    expect(url).not.toContain("private-token");
    expect(init.headers).toMatchObject({ Authorization: "Bearer private-token", Accept: "*/*" });
  });
});
