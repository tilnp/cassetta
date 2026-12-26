import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { http } from "msw";

import type { Schemas } from "../../api/client";
import {
  problem,
  useCharts,
  useHeatmap,
  useRewindPeriods,
  useSession,
  useSetup,
  useStreaks,
  useTotals,
  useViewer as answerViewer,
} from "../../test/handlers";
import { failRefetch, renderAt, resetTab, showTab } from "../../test/render";
import { server } from "../../test/server";

// asked records the stats operations requested, with their query.
function recordStats() {
  const asked: string[] = [];
  server.events.on("request:start", ({ request }) => {
    const url = new URL(request.url);
    if (url.pathname.startsWith("/api/stats/"))
      asked.push(`${url.pathname.slice(11)}?${url.searchParams.toString()}`);
  });
  return asked;
}

function guestViewer(timeframes: Schemas["TimeframeKind"][], heatmap = false) {
  answerViewer({ timeframes, heatmap, customRangeWholeMonths: true });
}

describe("HomePage", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useTotals({
      plays: 50240,
      durationMs: 123_456 * 60_000,
      artists: 4321,
      releases: 2100,
      tracks: 9876,
    });
    useStreaks();
    useHeatmap([{ date: "2026-12-13", plays: 12, durationMs: 0 }]);
    useCharts();
    useRewindPeriods();
  });
  afterEach(() => {
    server.events.removeAllListeners();
  });

  it("shows the admin the all-time stats, the heatmap, the picker and the three lists", async () => {
    const asked = recordStats();
    renderAt("/");
    const plays = await screen.findByText("50,240");
    const stats = screen.getByRole("region", { name: "All time" });
    expect(stats).toContainElement(plays);
    expect(
      within(stats).getByRole("button", { name: /^Listening time: 123,456 min/ }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("grid", { name: "Plays per day, the last 53 weeks" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Timeframe" })).toBeInTheDocument();
    for (const name of ["Top artists", "Top albums", "Top tracks"])
      expect(screen.getByRole("region", { name })).toBeInTheDocument();
    await screen.findAllByText("Artist 1");
    expect(asked).toEqual(
      expect.arrayContaining([
        "totals?timeframe=all-time",
        "streaks?timeframe=all-time",
        "heatmap?timeframe=all-time",
        "top-artists?timeframe=last-30-days&limit=5&offset=0",
        "top-releases?timeframe=last-30-days&limit=5&offset=0",
        "top-tracks?timeframe=last-30-days&limit=10&offset=0",
      ]),
    );
  });

  it("lists the address's timeframe", async () => {
    const asked = recordStats();
    renderAt("/?timeframe=last-365-days");
    await screen.findAllByText("Artist 1");
    expect(asked).toContain("top-artists?timeframe=last-365-days&limit=5&offset=0");
    expect(screen.getByRole("link", { name: "Year" })).toHaveAttribute("aria-current", "true");
  });

  it("leaves the heatmap out for a guest who may not see it, and never asks for it", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "last-365-days", "all-time"]);
    const asked = recordStats();
    renderAt("/");
    const plays = await screen.findByText("50,240");
    expect(screen.getByRole("region", { name: "All time" })).toContainElement(plays);
    await screen.findAllByText("Artist 1");
    expect(screen.queryByRole("region", { name: "Activity" })).toBeNull();
    expect(asked.some((a) => a.startsWith("heatmap"))).toBe(false);
  });

  // docs/design.md (Home): stats 2 : heatmap 3 side by side from 1280 px; the stats take the row alone without it.
  it("splits the top row 2 : 3 with the heatmap, and gives it to the stats without", async () => {
    const { unmount } = renderAt("/");
    await screen.findByRole("grid", { name: /^Plays per day/ });
    const row = () => screen.getByRole("region", { name: "All time" }).closest("[data-top-row]");
    expect(row()).toHaveClass("xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]");
    expect(row()).toContainElement(screen.getByRole("region", { name: "Activity" }));
    unmount();
    useSession("guest");
    guestViewer(["last-30-days", "all-time"]);
    renderAt("/");
    await screen.findByText("50,240");
    expect(row()).not.toHaveClass("xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]");
  });

  // docs/design.md (Home, Top lists): from 1280 px the artists' and albums' columns are --lead wide (six rows and
  // their card's frame), the tracks take the rest; the rows follow the lists' width, a container.
  it("gives the artists and albums the lead columns and the tracks the rest", async () => {
    renderAt("/");
    const lists = (await screen.findByRole("region", { name: "Top artists" })).closest(
      "[data-top-lists]",
    );
    expect(lists).toHaveClass("xl:grid-cols-[var(--lead)_var(--lead)_minmax(0,1fr)]");
    expect(lists?.parentElement).toHaveClass("@container");
    for (const name of ["Top albums", "Top tracks"])
      expect(lists).toContainElement(screen.getByRole("region", { name }));
  });

  it("shows a guest the heatmap when the admin allows it", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "all-time"], true);
    renderAt("/");
    expect(
      await screen.findByRole("grid", { name: "Plays per day, the last 53 weeks" }),
    ).toBeInTheDocument();
  });

  // docs/design.md (Heatmap): a day opens its week in Rewind; a guest without weeks gets the month; one that isn't over yet too.
  describe("a day of the heatmap", () => {
    const day = (name: string) => screen.findByRole("gridcell", { name });

    it("opens its week", async () => {
      renderAt("/");
      const friday = await day("Fri, 4 Dec 2026: no plays");
      await waitFor(() => {
        expect(friday).toHaveAccessibleDescription("Opens Week 49, 2026");
      });
      fireEvent.click(friday);
      expect(await screen.findByRole("heading", { level: 1, name: "Week 49, 2026" })).toBeVisible();
    });

    it("opens the running week's page, which says when it opens", async () => {
      renderAt("/");
      const monday = await day("Mon, 7 Dec 2026: no plays");
      await waitFor(() => {
        expect(monday).toHaveAccessibleDescription("Opens Week 50, 2026");
      });
      fireEvent.click(monday);
      expect(
        await screen.findByRole("heading", { name: /^This week's Rewind is available on/ }),
      ).toBeVisible();
    });

    it("opens its month for a guest without weeks, a running one too", async () => {
      useSession("guest");
      answerViewer({ timeframes: ["all-time"], rewind: [{ kind: "month", from: "2026-01" }] });
      useRewindPeriods(["month"]);
      renderAt("/");
      await waitFor(async () => {
        expect(await day("Mon, 30 Nov 2026: no plays")).toHaveAccessibleDescription(
          "Opens November 2026",
        );
      });
      expect(await day("Tue, 1 Dec 2026: no plays")).toHaveAccessibleDescription(
        "Opens December 2026",
      );
    });

    // Decided by the owner, 2026-12-26: a button at the card's top says so, only where a day can open something.
    it.each([
      ["admin", undefined, "its week in Rewind"],
      ["guest", [{ kind: "week", from: null }], "its week in Rewind"],
      ["guest", [{ kind: "month", from: null }], "its month in Rewind"],
      [
        "guest",
        [
          { kind: "month", from: "2025-11" },
          { kind: "week", from: "2026-W45" },
        ],
        "its week or month in Rewind",
      ],
    ] as const)("is explained by a button: %s, %j", async (role, rewind, what) => {
      useSession(role);
      if (rewind) answerViewer({ timeframes: ["all-time"], rewind: [...rewind] });
      renderAt("/");
      await day("Fri, 4 Dec 2026: no plays");
      const card = screen.getByRole("region", { name: "Activity" });
      fireEvent.click(within(card).getByRole("button", { name: "About the days" }));
      expect(within(card).getByText(new RegExp(`^Click a day to open ${what}\\.`))).toBeVisible();
    });

    it.each([
      [[]],
      [[{ kind: "year", from: null }]],
      [[{ kind: "all-time", from: null }]],
    ] as const)("isn't explained to a guest who can't open one: %j", async (rewind) => {
      useSession("guest");
      answerViewer({ timeframes: ["all-time"], rewind: [...rewind] });
      renderAt("/");
      await day("Fri, 4 Dec 2026: no plays");
      expect(screen.queryByRole("button", { name: "About the days" })).toBeNull();
    });

    it("opens nothing for a guest without Rewind, which isn't asked for", async () => {
      useSession("guest");
      answerViewer({ timeframes: ["all-time"], rewind: [] });
      const asked = vi.fn();
      server.use(http.get("/api/rewind", asked));
      renderAt("/");
      expect(await day("Fri, 4 Dec 2026: no plays")).not.toHaveAccessibleDescription();
      expect(asked).not.toHaveBeenCalled();
    });

    it("opens nothing while Rewind's periods can't be read, and the page stands", async () => {
      server.use(http.get("/api/rewind", () => problem(503)));
      renderAt("/");
      expect(await day("Fri, 4 Dec 2026: no plays")).not.toHaveAccessibleDescription();
      expect(screen.queryByRole("alert")).toBeNull();
    });
  });

  it("leaves the all-time stats and heatmap out when the viewer may not use all time", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "last-365-days", "month", "year"], true);
    const asked = recordStats();
    renderAt("/");
    await screen.findAllByText("Artist 1");
    expect(screen.queryByRole("region", { name: "All time" })).toBeNull();
    expect(screen.queryByRole("region", { name: "Activity" })).toBeNull();
    expect(asked.some((a) => a.includes("all-time"))).toBe(false);
    expect(
      within(screen.getByRole("navigation", { name: "Timeframe" })).getAllByRole("link"),
    ).toHaveLength(2);
  });

  it("shows a guest without timeframes one empty state, and asks for no statistic", async () => {
    useSession("guest");
    guestViewer([]);
    const asked = recordStats();
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "Nothing to show yet" })).toBeInTheDocument();
    expect(screen.getByText("The owner hasn't made any statistics public.")).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Timeframe" })).toBeNull();
    expect(asked).toEqual([]);
  });

  it("shows the admin how to get listens when there are none", async () => {
    useTotals();
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Import an export" })).toHaveAttribute(
      "href",
      "/settings/data",
    );
    expect(screen.getByRole("link", { name: "Sync from ListenBrainz" })).toHaveAttribute(
      "href",
      "/settings/sync",
    );
    expect(screen.queryByRole("navigation", { name: "Timeframe" })).toBeNull();
  });

  it("shows a guest the empty state without admin links", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "all-time"]);
    useTotals();
    renderAt("/");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(screen.getByText("There is nothing to show yet.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Import an export" })).toBeNull();
  });

  it("shows skeletons while the statistics load", async () => {
    server.use(
      http.get("/api/stats/totals", () => new Promise<never>(() => undefined)),
      http.get("/api/stats/heatmap", () => new Promise<never>(() => undefined)),
    );
    renderAt("/");
    expect(await screen.findByText("Loading the all-time stats")).toBeInTheDocument();
    expect(screen.getByText("Loading the activity")).toBeInTheDocument();
  });

  it("shows the overview's skeleton while the viewer loads", () => {
    server.use(http.get("/api/viewer", () => new Promise<never>(() => undefined)));
    renderAt("/");
    expect(screen.getByText("Loading the overview")).toBeInTheDocument();
    // The lists' cards already carry their headings, as loaded (ADR-0005).
    for (const name of ["Top artists", "Top albums", "Top tracks"])
      expect(screen.getByRole("region", { name })).toBeInTheDocument();
  });

  it("guesses the loaded layout from the address and the role while the viewer loads", async () => {
    server.use(http.get("/api/viewer", () => new Promise<never>(() => undefined)));
    const { container, unmount } = renderAt("/?timeframe=all-time");
    // The admin always has the heatmap and six kinds; all time has no custom row.
    expect(await screen.findByRole("region", { name: "Activity" })).toBeInTheDocument();
    await waitFor(() => {
      expect(container.querySelectorAll('[data-skeleton="picker-segment"]')).toHaveLength(6);
    });
    expect(container.querySelector('[data-skeleton="picker-custom"]')).toBeNull();
    unmount();

    useSession("guest"); // a guest's heatmap is on by default, with three kinds
    const guest = renderAt("/?timeframe=custom");
    await screen.findByText("Loading the overview");
    expect(screen.getByRole("region", { name: "Activity" })).toBeInTheDocument();
    expect(guest.container.querySelectorAll('[data-skeleton="picker-segment"]')).toHaveLength(3);
    expect(guest.container.querySelector('[data-skeleton="picker-custom"]')).not.toBeNull();
  });

  it("keeps the overview when a background check of the viewer fails", async () => {
    const { client } = renderAt("/?timeframe=all-time");
    await screen.findByText("Artist 3");
    const region = screen.getByRole("region", { name: "Top artists" });
    server.use(http.get("/api/viewer", () => problem(503)));
    await act(() => client.refetchQueries({ queryKey: ["viewer"] }).catch(() => undefined));
    expect(client.getQueryState(["viewer"])?.status).toBe("error");
    expect(screen.getByRole("region", { name: "Top artists" })).toBe(region);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // Question 47: all of the overview's statistics, the open dialog's too (src/api/refresh.test.tsx has the rule).
  it("asks for its statistics again after 15 minutes and when the tab becomes visible", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const asked = recordStats();
      renderAt("/?timeframe=last-30-days&top=artists");
      await screen.findByText("50,240");
      await within(await screen.findByRole("dialog")).findByText("Artist 3");
      await screen.findByText("Track 3");
      const once = [...asked].sort();
      expect(once).toEqual([
        "heatmap?timeframe=all-time",
        "streaks?timeframe=all-time",
        "top-artists?timeframe=last-30-days&limit=25&offset=0",
        "top-artists?timeframe=last-30-days&limit=5&offset=0",
        "top-releases?timeframe=last-30-days&limit=5&offset=0",
        "top-tracks?timeframe=last-30-days&limit=10&offset=0",
        "totals?timeframe=all-time",
      ]);
      asked.length = 0;
      await act(() => vi.advanceTimersByTimeAsync(15 * 60_000));
      expect([...asked].sort()).toEqual(once);
      asked.length = 0;
      showTab(false);
      await act(() => vi.advanceTimersByTimeAsync(60 * 60_000));
      expect(asked).toEqual([]);
      showTab(true);
      await waitFor(() => {
        expect([...asked].sort()).toEqual(once);
      });
    } finally {
      vi.useRealTimers();
      resetTab();
    }
  });

  it("never asks again for a heatmap the guest may not see", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "all-time"]);
    const asked = recordStats();
    renderAt("/");
    await screen.findByText("50,240");
    await screen.findByText("Track 3");
    asked.length = 0;
    showTab(true);
    await waitFor(() => {
      expect(asked).toContain("totals?timeframe=all-time");
    });
    expect(asked.filter((a) => a.startsWith("heatmap"))).toEqual([]);
    resetTab();
  });

  // A refresh that fails says nothing about what is shown (owner, 2026-12-23).
  it("keeps the stats, the heatmap and the lists when a refresh fails", async () => {
    const { client } = renderAt("/?timeframe=all-time");
    await screen.findByText("50,240");
    await screen.findByRole("grid", { name: /^Plays per day/ });
    for (const name of ["Artist 3", "Album 3", "Track 3"]) await screen.findByText(name);
    server.use(
      http.get("/api/stats/:chart", () => problem(503)),
      http.get("/api/rewind", () => problem(503)),
    );
    await failRefetch(client, ["stats"]);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText("50,240")).toBeInTheDocument();
    expect(screen.getByRole("grid", { name: /^Plays per day/ })).toBeInTheDocument();
    expect(
      screen.getByRole("gridcell", { name: "Fri, 4 Dec 2026: no plays" }),
    ).toHaveAccessibleDescription("Opens Week 49, 2026");
    for (const name of ["Artist 3", "Album 3", "Track 3"])
      expect(screen.getByText(name)).toBeInTheDocument();
  });

  it("shows the admin a failure with its request id, in the stats block", async () => {
    server.use(http.get("/api/stats/totals", () => problem(500)));
    renderAt("/");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("req-500");
    expect(screen.getByRole("region", { name: "All time" })).toContainElement(alert);
  });

  it("shows a guest a failure without the request id", async () => {
    useSession("guest");
    guestViewer(["last-30-days", "all-time"]);
    server.use(http.get("/api/stats/totals", () => problem(500)));
    renderAt("/");
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Something went wrong");
    expect(alert).not.toHaveTextContent("req-500");
  });

  it("shows a failure of the viewer", async () => {
    server.use(http.get("/api/viewer", () => problem(500)));
    renderAt("/");
    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
  });

  it("shows a failure of the heatmap in its card", async () => {
    server.use(http.get("/api/stats/heatmap", () => problem(503)));
    renderAt("/");
    const alert = await screen.findByRole("alert");
    expect(screen.getByRole("region", { name: "Activity" })).toContainElement(alert);
  });

  it("shows the current streak under the heatmap", async () => {
    renderAt("/");
    await screen.findByRole("grid", { name: /^Plays per day/ });
    const activity = screen.getByRole("region", { name: "Activity" });
    expect(await within(activity).findByText("Current streak · 3 days")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "All time" })).not.toHaveTextContent(
      "Current streak",
    );
  });

  it("names the streak dates only when the API gives them", async () => {
    useStreaks({ longest: { days: 4, first: null, last: null } });
    renderAt("/");
    await screen.findByRole("button", { name: /^Listening time/ });
    const region = screen.getByRole("region", { name: "All time" });
    await waitFor(() => {
      expect(
        within(region).getByText("Longest streak", { selector: "dt" }).nextElementSibling,
      ).toHaveTextContent(/^4 days$/);
    });
    expect(region.querySelector("[data-streak-dates]")).toBeEmptyDOMElement(); // no dates under it
  });
});
