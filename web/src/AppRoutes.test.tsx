import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router";

import { AppRoutes } from "./AppRoutes";
import {
  importJob,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
  useTotals,
} from "./test/handlers";
import { renderAt } from "./test/render";
import { server } from "./test/server";

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="address">{pathname + search + hash}</output>;
}

describe("routes", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useTotals();
  });

  it.each([
    ["/", "Overview"],
    ["/login", "Sign in"],
    ["/setup", "Set up Cassetta"],
    ["/settings", "Settings"],
    ["/settings/sync", "Settings"],
  ])("%s renders its page", async (path, heading) => {
    if (path === "/setup") useSetup(false); // once setup is done, /setup goes home
    renderAt(path);
    expect(await screen.findByRole("heading", { level: 1, name: heading })).toBeInTheDocument();
  });

  // The import lives in Settings › Data (owner, PR #11), its own page since 2026-12-15; /import stays as an alias, the
  // job kept.
  it.each([
    ["/import", "/settings/data"],
    ["/import?job=7", "/settings/data?job=7"],
  ])("%s redirects to %s", async (path, target) => {
    useSettings();
    useSyncs();
    useRestore();
    server.use(
      http.get("/api/imports/7", () => HttpResponse.json(importJob({ status: "running" }))),
    );
    renderAt(
      path,
      <>
        <AppRoutes />
        <Where />
      </>,
    );
    expect(await screen.findByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    expect(screen.getByRole("status", { name: "address" }).textContent).toBe(target);
    expect(
      within(screen.getByRole("region", { name: "Data" })).getByLabelText(
        "ListenBrainz export (.zip)",
      ),
    ).toBeInTheDocument();
  });

  it("has no full-chart pages: the top 25 is the overview's dialog", () => {
    renderAt("/top/artists?timeframe=all-time");
    expect(screen.getByRole("heading", { level: 1, name: "Page not found" })).toBeInTheDocument();
  });

  it("renders the not-found page for an unknown route, with a link home", async () => {
    renderAt("/no/such/page");
    expect(screen.getByRole("heading", { level: 1, name: "Page not found" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("link", { name: "Go to the overview" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });
});
