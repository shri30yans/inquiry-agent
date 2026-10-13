import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiUrl, inWorkspace, request } from "./client";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

afterEach(() => {
  vi.unstubAllGlobals();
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
});
