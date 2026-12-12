import { http, HttpResponse } from "msw";

import { server } from "../test/server";
import { CSRF_HEADER, createApiClient } from "./client";

describe("the API client", () => {
  it("makes a typed call", async () => {
    server.use(http.get("/api/session", () => HttpResponse.json({ role: "admin" })));
    const { data, error } = await createApiClient().GET("/api/session");
    expect(error).toBeUndefined();
    expect(data?.role).toBe("admin");
  });

  it("sends the CSRF header on a mutation", async () => {
    let header: string | null = "unset";
    server.use(
      http.post("/api/setup", ({ request }) => {
        header = request.headers.get(CSRF_HEADER);
        return HttpResponse.json({ lbUsername: "listener" }, { status: 201 });
      }),
    );
    await createApiClient().POST("/api/setup", { body: { lbUsername: "listener" } });
    expect(header).toBe("1");
  });

  it("sends no CSRF header on a GET", async () => {
    let header: string | null = "unset";
    server.use(
      http.get("/api/setup", ({ request }) => {
        header = request.headers.get(CSRF_HEADER);
        return HttpResponse.json({ complete: false });
      }),
    );
    await createApiClient().GET("/api/setup");
    expect(header).toBeNull();
  });

  it("returns a problem as the error", async () => {
    server.use(
      http.get("/api/settings", () =>
        HttpResponse.json(
          { type: "about:blank", title: "Unauthorized", status: 401, requestId: "r1" },
          { status: 401, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    const { data, error, response } = await createApiClient().GET("/api/settings");
    expect(data).toBeUndefined();
    expect(response.status).toBe(401);
    expect(error).toMatchObject({ status: 401, requestId: "r1" });
  });
});
