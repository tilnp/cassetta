import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, useSession, useSetup, useTotals } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

async function submit(name: string) {
  await userEvent.type(await screen.findByLabelText("ListenBrainz username"), name);
  await userEvent.click(screen.getByRole("button", { name: "Save and continue" }));
}

describe("first-run setup", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(false);
    useTotals();
  });

  it("sends the admin to setup until it is done", async () => {
    renderAt("/settings");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Set up Cassetta" }),
    ).toBeInTheDocument();
  });

  it("saves the username and shows the empty overview", async () => {
    let body: unknown;
    server.use(
      http.post("/api/setup", async ({ request }) => {
        body = await request.json();
        useSetup(true);
        return HttpResponse.json({ lbUsername: "listener" }, { status: 201 });
      }),
    );
    renderAt("/setup");
    await submit("listener");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(body).toEqual({ lbUsername: "listener" });
  });

  it("shows the field error of a 400", async () => {
    server.use(
      http.post("/api/setup", () =>
        problem(400, {}, { errors: [{ path: "/lbUsername", rule: "invalid" }] }),
      ),
    );
    renderAt("/setup");
    await submit(" spaced ");
    await screen.findByText(/Not a ListenBrainz username/);
    const field = screen.getByLabelText("ListenBrainz username");
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveAccessibleDescription(
      /Not a ListenBrainz username: no spaces at either end, no control characters\./,
    );
  });

  it("goes home when setup was done meanwhile (409)", async () => {
    server.use(
      http.post("/api/setup", () => {
        useSetup(true);
        return problem(409);
      }),
    );
    renderAt("/setup");
    await submit("listener");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  it("sends the admin home from setup once it is done", async () => {
    useSetup(true);
    renderAt("/setup");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });
});
