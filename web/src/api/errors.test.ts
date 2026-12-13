import { http, HttpResponse } from "msw";

import { server } from "../test/server";
import { createApiClient } from "./client";
import { ApiError, NetworkError, call, shouldRetry, viewStateOf } from "./errors";

function problem(
  status: number,
  extra: Record<string, unknown> = {},
  headers: Record<string, string> = {},
) {
  return HttpResponse.json(
    { type: "about:blank", title: "t", status, requestId: "req-1", ...extra },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
}

async function errorOf(status: number, headers: Record<string, string> = {}): Promise<unknown> {
  server.use(http.get("/api/settings", () => problem(status, {}, headers)));
  try {
    await call(createApiClient().GET("/api/settings"));
  } catch (e) {
    return e;
  }
  throw new Error("call did not throw");
}

describe("call", () => {
  it("returns the data of a success", async () => {
    server.use(http.get("/api/session", () => HttpResponse.json({ role: "guest" })));
    await expect(call(createApiClient().GET("/api/session"))).resolves.toEqual({ role: "guest" });
  });

  it("throws an ApiError with the status, the problem and Retry-After", async () => {
    const err = await errorOf(429, { "Retry-After": "7" });
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 429, retryAfter: 7, problem: { requestId: "req-1" } });
  });

  it("throws a NetworkError when the request never gets an answer", async () => {
    server.use(http.get("/api/session", () => HttpResponse.error()));
    await expect(call(createApiClient().GET("/api/session"))).rejects.toBeInstanceOf(NetworkError);
  });

  // Review finding 5: a proxy answering an API path with a 200 HTML page is no network failure.
  it("throws a plain error, not offline, for a success whose body isn't JSON", async () => {
    server.use(
      http.get(
        "/api/session",
        () => new HttpResponse("<!doctype html>", { headers: { "Content-Type": "text/html" } }),
      ),
    );
    const err = await call(createApiClient().GET("/api/session")).catch((e: unknown) => e);
    expect(err).not.toBeInstanceOf(NetworkError);
    expect(viewStateOf(err)).toEqual({ kind: "error" });
    expect(shouldRetry(0, err)).toBe(false);
  });

  it("keeps no problem from a body that isn't one", async () => {
    server.use(http.get("/api/settings", () => new HttpResponse("oops", { status: 502 })));
    const err = await call(createApiClient().GET("/api/settings")).catch((e: unknown) => e);
    expect(err).toMatchObject({ status: 502, problem: undefined });
  });
});

describe("viewStateOf", () => {
  it("maps 401 to unauthorized", async () => {
    expect(viewStateOf(await errorOf(401))).toEqual({ kind: "unauthorized" });
  });
  it("maps 404 to not-found", async () => {
    expect(viewStateOf(await errorOf(404))).toEqual({ kind: "not-found" });
  });
  it("maps 409 to busy", async () => {
    expect(viewStateOf(await errorOf(409))).toEqual({ kind: "busy" });
  });
  it("maps a network failure to offline", () => {
    expect(viewStateOf(new NetworkError())).toEqual({ kind: "offline" });
  });
  it("maps a 5xx to error with the request id", async () => {
    expect(viewStateOf(await errorOf(500))).toEqual({
      kind: "error",
      status: 500,
      requestId: "req-1",
    });
    expect(viewStateOf(await errorOf(503))).toEqual({
      kind: "error",
      status: 503,
      requestId: "req-1",
    });
  });
  it("maps another 4xx to error, with Retry-After for a 429", async () => {
    expect(viewStateOf(await errorOf(403))).toEqual({
      kind: "error",
      status: 403,
      requestId: "req-1",
    });
    expect(viewStateOf(await errorOf(429, { "Retry-After": "30" }))).toEqual({
      kind: "error",
      status: 429,
      requestId: "req-1",
      retryAfter: 30,
    });
  });
  it("maps anything else to error", () => {
    expect(viewStateOf(new Error("boom"))).toEqual({ kind: "error" });
  });
});

describe("shouldRetry", () => {
  it("never retries a 4xx", () => {
    for (const status of [400, 401, 403, 404, 409, 429]) {
      expect(shouldRetry(0, new ApiError(status, undefined, undefined))).toBe(false);
    }
  });
  it("retries a 5xx or a network failure twice", () => {
    expect(shouldRetry(0, new ApiError(503, undefined, undefined))).toBe(true);
    expect(shouldRetry(1, new NetworkError())).toBe(true);
    expect(shouldRetry(2, new NetworkError())).toBe(false);
  });
});
