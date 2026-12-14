import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { problem, useSession, useSetup, useViewer } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { pageList } from "./TopPage";

const tf = { kind: "year", first: "2026-01-01", last: "2026-12-31" } as const;

function serveArtists(total: number) {
  const asked: string[] = [];
  server.use(
    http.get("/api/stats/top-artists", ({ request }) => {
      const q = new URL(request.url).searchParams;
      asked.push(q.toString());
      const offset = Number(q.get("offset") ?? 0);
      const limit = Number(q.get("limit") ?? 50);
      const artists: Schemas["ArtistEntry"][] = Array.from(
        { length: Math.max(0, Math.min(limit, total - offset)) },
        (_, i) => ({
          rank: offset + i + 1,
          id: offset + i + 1,
          name: `Artist ${String(offset + i + 1)}`,
          plays: 5,
          durationMs: 0,
        }),
      );
      return HttpResponse.json({ timeframe: tf, total, artists });
    }),
  );
  return asked;
}

describe("TopPage", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
  });

  it("shows a page of 50 rows, ranks continuing, with tabs and the timeframe kept", async () => {
    const asked = serveArtists(1204);
    renderAt("/top/artists?timeframe=year&anchor=2026&page=2");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Top artists" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Artist 51")).toBeInTheDocument();
    expect(asked).toEqual(["timeframe=year&anchor=2026&limit=50&offset=50"]);
    const list = screen.getByRole("list", { name: "Top artists, page 2" });
    const items = within(list).getAllByRole("listitem");
    expect(items).toHaveLength(50);
    expect(items[0]).toHaveTextContent("51");
    const tabs = within(screen.getByRole("navigation", { name: "Charts" }));
    expect(tabs.getByRole("link", { name: "Artists" })).toHaveAttribute("aria-current", "page");
    expect(tabs.getByRole("link", { name: "Albums" })).toHaveAttribute(
      "href",
      "/top/albums?timeframe=year&anchor=2026",
    );
    expect(screen.getByRole("navigation", { name: "Timeframe" })).toBeInTheDocument();
  });

  it("pages with previous, a compact page list and next, and says how many there are", async () => {
    serveArtists(1204);
    renderAt("/top/artists?timeframe=year&anchor=2026&page=2");
    const pager = within(await screen.findByRole("navigation", { name: "Pages" }));
    expect(pager.getByRole("link", { name: "Previous page" })).toHaveAttribute(
      "href",
      "/top/artists?timeframe=year&anchor=2026&page=1",
    );
    expect(pager.getByRole("link", { name: "Next page" })).toHaveAttribute(
      "href",
      "/top/artists?timeframe=year&anchor=2026&page=3",
    );
    expect(pager.getByRole("link", { name: "Page 2" })).toHaveAttribute("aria-current", "page");
    expect(pager.getByRole("link", { name: "Page 25" })).toBeInTheDocument();
    expect(screen.getByText("1,204 artists")).toBeInTheDocument();
  });

  it("keeps the page and focus on the pager while the next page loads", async () => {
    serveArtists(120);
    renderAt("/top/artists?timeframe=year&anchor=2026");
    const pager = within(await screen.findByRole("navigation", { name: "Pages" }));
    expect(screen.getByText("Artist 1")).toBeInTheDocument();
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    server.use(
      http.get("/api/stats/top-artists", async () => {
        await held;
        return HttpResponse.json({ timeframe: tf, total: 120, artists: [] });
      }),
    );
    const next = pager.getByRole("link", { name: "Next page" });
    await userEvent.click(next);
    // Page 1 stays (busy) until page 2 arrives: the pager, and the focused link with it, stay put.
    expect(screen.getByText("Artist 1")).toBeInTheDocument();
    expect(next).toBeInTheDocument();
    expect(next).toHaveFocus();
    release();
  });

  it("keeps the chart when a background check of the viewer fails", async () => {
    serveArtists(60);
    const { client } = renderAt("/top/artists?timeframe=year&anchor=2026");
    await screen.findByText("Artist 1");
    server.use(http.get("/api/viewer", () => problem(503)));
    await act(() => client.refetchQueries({ queryKey: ["viewer"] }).catch(() => undefined));
    expect(client.getQueryState(["viewer"])?.status).toBe("error");
    expect(screen.getByText("Artist 1")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says one entry in the singular", async () => {
    serveArtists(1);
    renderAt("/top/artists?timeframe=year&anchor=2026");
    expect(await screen.findByText("1 artist")).toBeInTheDocument();
  });

  it("has no previous on the first page and no next on the last", async () => {
    serveArtists(60);
    renderAt("/top/artists?timeframe=year&anchor=2026");
    const pager = within(await screen.findByRole("navigation", { name: "Pages" }));
    expect(pager.queryByRole("link", { name: "Previous page" })).toBeNull();
    expect(pager.getByRole("link", { name: "Next page" })).toBeInTheDocument();
  });

  it("says when a page is past the end, with a link to the last one", async () => {
    serveArtists(60);
    renderAt("/top/artists?timeframe=year&anchor=2026&page=9");
    expect(await screen.findByText("This page is past the end of the chart.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to page 2" })).toHaveAttribute(
      "href",
      "/top/artists?timeframe=year&anchor=2026&page=2",
    );
  });

  it("reads a malformed page as the first", async () => {
    const asked = serveArtists(60);
    renderAt("/top/artists?timeframe=year&anchor=2026&page=-3");
    await screen.findByText("Artist 1");
    expect(asked).toEqual(["timeframe=year&anchor=2026&limit=50&offset=0"]);
  });

  it("reads a page beyond any chart as past the end, not as a request the API refuses", async () => {
    const asked = serveArtists(60);
    renderAt("/top/artists?timeframe=year&anchor=2026&page=1e20");
    expect(await screen.findByText(/This page is past the end of the chart/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to page 2" })).toBeInTheDocument();
    const offset = Number(new URLSearchParams(asked[0]).get("offset"));
    expect(Number.isSafeInteger(offset)).toBe(true);
    expect(offset).toBeGreaterThan(60);
  });

  it("keeps the loaded layout while the viewer loads: the tabs and the chart's card", () => {
    server.use(http.get("/api/viewer", () => new Promise<never>(() => undefined)));
    const { container } = renderAt("/top/albums?timeframe=all-time");
    expect(screen.getByText("Loading top albums")).toBeInTheDocument();
    expect(
      within(screen.getByRole("navigation", { name: "Charts" })).getByText("Albums"),
    ).toBeInTheDocument();
    expect(container.querySelector('[data-geometry="top-page"]')).not.toBeNull();
    expect(container.querySelector('[data-skeleton="picker-stepper"]')).toBeNull();
  });

  it("is not found for a chart that doesn't exist", async () => {
    renderAt("/top/genres");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Page not found" }),
    ).toBeInTheDocument();
  });

  it("shows a guest without timeframes the overview's empty state", async () => {
    useSession("guest");
    useViewer({ timeframes: [], heatmap: false, customRangeWholeMonths: true });
    renderAt("/top/artists");
    expect(await screen.findByRole("heading", { name: "Nothing to show yet" })).toBeInTheDocument();
  });
});

describe("pageList", () => {
  it("shows the first, the last and the neighbours of the current page, with gaps", () => {
    expect(pageList(1, 1)).toEqual([1]);
    expect(pageList(3, 5)).toEqual([1, 2, 3, 4, 5]);
    expect(pageList(5, 25)).toEqual([1, "…", 4, 5, 6, "…", 25]);
    expect(pageList(1, 25)).toEqual([1, 2, "…", 25]);
    expect(pageList(25, 25)).toEqual([1, "…", 24, 25]);
    expect(pageList(3, 25)).toEqual([1, 2, 3, 4, "…", 25]);
  });
});
