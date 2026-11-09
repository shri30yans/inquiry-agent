/**
 * Typed HTTP client for the Inquiry API. Every request is same-origin and
 * authenticated by a Supabase access token; tenant-scoped endpoints take the
 * workspace id explicitly so no request can silently target the wrong tenant.
 */

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }

  get isUnauthorized(): boolean {
    return this.status === 401;
  }
}

/** A successful HTTP response did not match the contract expected by its caller. */
export class ApiContractError extends Error {
  readonly path: string;

  constructor(path: string, cause: unknown) {
    super(`The server returned an invalid response for ${path}.`, { cause });
    this.name = "ApiContractError";
    this.path = path;
  }
}

type QueryValue = string | number | boolean | null | undefined;
export type Query = Record<string, QueryValue>;

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export interface RequestOptions {
  method?: Method;
  query?: Query;
  /** A JSON-serialisable value, or FormData for multipart uploads. */
  body?: unknown;
  signal?: AbortSignal;
  /** Fences identity-bound commands against a provider account change. */
  expectedUserId?: string;
}

const API_ROOT = "/api";

export function apiUrl(path: string, query: Query = {}): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== "") params.set(key, String(value));
  }
  const search = params.toString();
  return `${API_ROOT}${path}${search ? `?${search}` : ""}`;
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const response = await authenticatedFetch(path, { ...options, accept: "application/json" });
  const payload = await readPayload(response);
  if (!response.ok) {
    throw new ApiError(response.status, errorMessage(payload, response.status));
  }
  return payload as T;
}

/** Validates untrusted JSON before exposing it to feature code or query caches. */
export async function requestValidated<T>(
  path: string,
  parse: (payload: unknown) => T,
  options: RequestOptions = {},
): Promise<T> {
  const payload = await request<unknown>(path, options);
  try {
    return parse(payload);
  } catch (cause) {
    throw new ApiContractError(path, cause);
  }
}

/** Fetches an authenticated binary response without putting credentials in the URL. */
export async function requestBlob(path: string, options: Omit<RequestOptions, "body"> = {}): Promise<Blob> {
  const response = await authenticatedFetch(path, { ...options, accept: "*/*" });
  if (!response.ok) {
    const payload = await readPayload(response);
    throw new ApiError(response.status, errorMessage(payload, response.status));
  }
  return response.blob();
}

async function authenticatedFetch(
  path: string,
  { method = "GET", query, body, signal, expectedUserId, accept }: RequestOptions & { accept: string },
): Promise<Response> {
  const headers: Record<string, string> = { Accept: accept };
  const { data } = await supabase.auth.getSession();
  if (expectedUserId && data.session?.user.id !== expectedUserId) {
    throw new ApiError(409, "Your sign-in changed. Please try again.");
  }
  if (data.session) headers.Authorization = `Bearer ${data.session.access_token}`;
  const init: RequestInit = { method, credentials: "same-origin", headers };
  if (signal) init.signal = signal;
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.body = JSON.stringify(body);
    headers["Content-Type"] = "application/json";
  }
  return fetch(apiUrl(path, query), init);
}

async function readPayload(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined;
  const type = response.headers.get("Content-Type") ?? "";
  if (!type.includes("application/json")) return undefined;
  try {
    return (await response.json()) as unknown;
  } catch {
    return undefined;
  }
}

function errorMessage(payload: unknown, status: number): string {
  if (typeof payload === "object" && payload !== null && "error" in payload && typeof payload.error === "string") {
    return payload.error;
  }
  return status >= 500 ? "The server could not complete the request. Try again shortly." : "The request could not be completed.";
}

/** Adds the workspace scope expected by tenant endpoints. */
export function inWorkspace(workspaceId: string, query: Query = {}): Query {
  return { ...query, org: workspaceId };
}
import { supabase } from "@/shared/api/supabase";
