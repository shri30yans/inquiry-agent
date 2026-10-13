import { vi } from "vitest";

/** One request the code under test sent, with its JSON body parsed. */
export interface RecordedRequest {
  method: string;
  url: URL;
  body: unknown;
}

export interface ApiResponse {
  /** Defaults to 200. */
  status?: number;
  /** Serialised as JSON; omitted for 204 or when undefined. */
  body?: unknown;
}

export type Responder = (request: RecordedRequest) => ApiResponse;

/** A fixed response, or one computed from the request. */
export type RouteHandler = ApiResponse | Responder;

/** Replaces fetch with `respond` and records every request in the order it was sent. */
export function stubFetch(respond: Responder): RecordedRequest[] {
  const requests: RecordedRequest[] = [];
  vi.stubGlobal("fetch", (input: string, init: RequestInit = {}) => {
    const request: RecordedRequest = {
      method: init.method ?? "GET",
      url: new URL(input, "http://localhost"),
      body: typeof init.body === "string" ? JSON.parse(init.body) : undefined,
    };
    requests.push(request);
    const { status = 200, body } = respond(request);
    const text = status === 204 || body === undefined ? null : JSON.stringify(body);
    return Promise.resolve(new Response(text, { status, headers: { "Content-Type": "application/json" } }));
  });
  return requests;
}

/**
 * Replaces fetch with routes keyed by "METHOD /api/path" (path without the
 * query string). Requests to any other route answer 404.
 */
export function mockApi(routes: Record<string, RouteHandler>): RecordedRequest[] {
  return stubFetch((request) => {
    const key = `${request.method} ${request.url.pathname}`;
    const route = routes[key];
    if (route === undefined) return { status: 404, body: { error: `no mock for ${key}` } };
    return typeof route === "function" ? route(request) : route;
  });
}

/** The first recorded request with this method and path (without the query string). */
export function findRequest(requests: readonly RecordedRequest[], method: string, path: string): RecordedRequest | undefined {
  return requests.find((request) => request.method === method && request.url.pathname === path);
}
