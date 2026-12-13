import { screen, within } from "@testing-library/react";
import { http } from "msw";

import { problem, useSession, useSetup, useTotals } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

describe("HomePage (until M8b)", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
  });

  it("shows a skeleton while the totals load", () => {
    server.use(http.get("/api/stats/totals", () => new Promise<never>(() => undefined)));
    renderAt("/");
    expect(screen.getByRole("status")).toHaveTextContent("Loading the totals");
  });

  it("shows the all-time totals", async () => {
    useTotals({
      plays: 66162,
      durationMs: 125 * 3_600_000,
      artists: 4321,
      releases: 2100,
      tracks: 9876,
    });
    renderAt("/");
    await screen.findByText("66,162");
    const region = screen.getByRole("region", { name: "All time" });
    expect(within(region).getByText("66,162")).toBeInTheDocument();
    expect(within(region).getByText("125 h")).toBeInTheDocument();
    expect(within(region).getByText("4,321")).toBeInTheDocument();
  });

  it("shows the admin how to get listens when there are none", async () => {
    useTotals();
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Import an export" })).toHaveAttribute(
      "href",
      "/settings#data",
    );
    expect(screen.getByRole("link", { name: "Sync from ListenBrainz" })).toHaveAttribute(
      "href",
      "/settings#sync",
    );
  });

  it("shows a guest the empty state without admin links", async () => {
    useSession("guest");
    useTotals();
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Import an export" })).toBeNull();
  });

  it("tells a guest when all time isn't shown to guests (403)", async () => {
    useSession("guest");
    server.use(http.get("/api/stats/totals", () => problem(403)));
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "Nothing to show yet" })).toBeInTheDocument();
    expect(screen.getByText("The owner hasn't made any statistics public.")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "All time" })).toBeNull();
  });

  it("shows the admin an error with the request id", async () => {
    server.use(http.get("/api/stats/totals", () => problem(500)));
    renderAt("/");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("shows a guest an error without the request id", async () => {
    useSession("guest");
    server.use(http.get("/api/stats/totals", () => problem(500)));
    renderAt("/");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Something went wrong");
    expect(alert).not.toHaveTextContent("req-500");
  });
});
