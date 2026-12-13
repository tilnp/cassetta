import type { Problem } from "./client";

// An API answer that isn't a success: its status, the problem+json body if it is one (ADR-0025), and Retry-After.
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly problem: Problem | undefined,
    readonly retryAfter: number | undefined,
  ) {
    super(`API answered ${String(status)}`);
    this.name = "ApiError";
  }
}

// The request got no answer: the browser is offline or the server can't be reached.
export class NetworkError extends Error {
  constructor() {
    super("network request failed");
    this.name = "NetworkError";
  }
}

function asProblem(body: unknown): Problem | undefined {
  if (typeof body !== "object" || body === null) return undefined;
  const b = body as Record<string, unknown>;
  if (typeof b["status"] !== "number" || typeof b["title"] !== "string") return undefined;
  return body as Problem;
}

function retryAfterOf(response: Response): number | undefined {
  const v = response.headers.get("Retry-After");
  if (v === null || !/^\d+$/.test(v)) return undefined;
  return Number(v);
}

interface Result<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

// call turns an openapi-fetch result into its data, or throws an ApiError or a NetworkError, so TanStack Query sees
// every failure as an error.
export async function call<T>(request: Promise<Result<T>>): Promise<T> {
  let result: Result<T>;
  try {
    result = await request;
  } catch (e) {
    // fetch rejects with a TypeError when no answer came; anything else (a success whose body isn't JSON, an abort)
    // is no network failure and stays what it is (review finding 5).
    if (e instanceof TypeError) throw new NetworkError();
    throw e;
  }
  if (!result.response.ok) {
    throw new ApiError(
      result.response.status,
      asProblem(result.error),
      retryAfterOf(result.response),
    );
  }
  return result.data as T;
}

// The failure states of a view (ADR-0005); busy is a 409: another job holds the lock or the state changed.
export type ErrorState =
  | { kind: "unauthorized" }
  | { kind: "not-found" }
  | { kind: "offline" }
  | { kind: "busy" }
  | { kind: "error"; status?: number; requestId?: string; retryAfter?: number };

export function viewStateOf(error: unknown): ErrorState {
  if (error instanceof NetworkError) return { kind: "offline" };
  if (!(error instanceof ApiError)) return { kind: "error" };
  switch (error.status) {
    case 401:
      return { kind: "unauthorized" };
    case 404:
      return { kind: "not-found" };
    case 409:
      return { kind: "busy" };
  }
  const state: ErrorState = { kind: "error", status: error.status };
  if (error.problem?.requestId !== undefined) state.requestId = error.problem.requestId;
  if (error.retryAfter !== undefined) state.retryAfter = error.retryAfter;
  return state;
}

// A 5xx or a lost connection may pass, so they are retried twice; a 4xx or an answer that can't be read won't change
// by asking again.
export function shouldRetry(failureCount: number, error: unknown): boolean {
  const transient =
    error instanceof NetworkError || (error instanceof ApiError && error.status >= 500);
  return transient && failureCount < 2;
}
