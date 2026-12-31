import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLocation } from "react-router";

import { viewerKey } from "../../api/viewer";
import { AppRoutes } from "../../AppRoutes";
import {
  problem,
  rewind,
  useRewind,
  useRewindPeriods,
  useSession,
  useSetup,
  useViewer,
} from "../../test/handlers";
import { frames, setMotion } from "../../test/motion";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { http, HttpResponse } from "msw";

function Where() {
  return <output aria-label="address">{useLocation().pathname}</output>;
}

function open(path: string) {
  return renderAt(
    path,
    <>
      <AppRoutes />
      <Where />
    </>,
  );
}

const address = () => screen.getByLabelText("address").textContent;

beforeEach(() => {
  useSession("admin");
  useSetup(true);
  useRewindPeriods();
  useRewind();
});

describe("the landing", () => {
  it("leads to the newest available year", async () => {
    open("/rewind");
    expect(await screen.findByRole("heading", { level: 1, name: "2025" })).toBeVisible();
    expect(address()).toBe("/rewind/2025");
    await waitFor(() => {
      expect(document.title).toBe("2025 · Rewind · Cassetta");
    });
  });

  it("leads a guest to the first kind that is open", async () => {
    useSession("guest");
    useRewindPeriods(["week", "all-time"]);
    open("/rewind");
    expect(await screen.findByRole("heading", { level: 1, name: "Week 49, 2026" })).toBeVisible();
    expect(address()).toBe("/rewind/2026-W49");
  });

  it("says so when nothing is open to guests", async () => {
    useSession("guest");
    useViewer({ rewind: [] });
    useRewindPeriods([]);
    open("/rewind");
    expect(await screen.findByRole("heading", { name: "Rewind isn't available" })).toBeVisible();
  });

  it("follows the viewer once a kind is opened to guests", async () => {
    useSession("guest");
    useViewer({ rewind: [] });
    useRewindPeriods([]);
    const { client } = open("/rewind");
    expect(await screen.findByRole("heading", { name: "Rewind isn't available" })).toBeVisible();
    useViewer({ rewind: [{ kind: "year", from: null }] });
    useRewindPeriods(["year"]);
    await client.refetchQueries({ queryKey: viewerKey }); // every minute, and when the tab is shown again
    expect(await screen.findByRole("heading", { level: 1, name: "2025" })).toBeVisible();
    expect(address()).toBe("/rewind/2025");
  });

  it("shows an error with a retry", async () => {
    server.use(http.get("/api/rewind", () => problem(500)));
    open("/rewind");
    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
    expect(screen.getByRole("button", { name: "Try again" })).toBeVisible();
  });
});

describe("a period", () => {
  const never = () => new Promise<never>(() => undefined);
  const main = () => screen.findByRole("region", { name: "In numbers" });

  it("shows its cards", async () => {
    open("/rewind/2025");
    expect(await main()).toHaveTextContent("1,234");
    expect(screen.queryByText(/^Preview/)).toBeNull();
  });

  it.each(["/api/rewind", "/api/rewind/:period"])("loads as the collage (%s)", async (path) => {
    server.use(http.get(path, never));
    const { container } = open("/rewind/2025");
    expect(await screen.findByText("Loading Rewind")).toHaveAttribute("role", "status");
    expect(screen.getByRole("heading", { level: 1, name: "2025" })).toBeVisible();
    expect(container.querySelector("[data-card='main']")).toBeInTheDocument();
  });

  it.each(["/api/rewind", "/api/rewind/:period"])(
    "shows an error with a retry (%s)",
    async (path) => {
      server.use(http.get(path, () => problem(503)));
      open("/rewind/2025");
      expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
      server.resetHandlers();
      useSession("admin");
      useSetup(true);
      useRewindPeriods();
      useRewind();
      await userEvent.click(screen.getByRole("button", { name: "Try again" }));
      expect(await main()).toBeVisible();
    },
  );

  it("says when the server can't be reached", async () => {
    server.use(http.get("/api/rewind/:period", () => HttpResponse.error()));
    open("/rewind/2025");
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach Cassetta");
  });

  it("says up to which day a year's preview runs", async () => {
    useRewindPeriods(undefined, {
      year: { to: "2026", preview: true, heard: ["2026"], upcoming: null },
    });
    useRewind({
      period: { ...rewind().period, address: "2026", preview: true, until: "2026-12-26" },
      breakdown: { by: "month", bars: [{ of: "2026-12", plays: 1, durationMs: 0, track: null }] },
    });
    open("/rewind/2026");
    expect(await screen.findByText("Preview up to 26 December")).toBeVisible();
    // By the viewer's today, 13 December in the tests.
    expect(await screen.findByRole("option", { name: /^December 2026 so far/ })).toBeVisible();
  });
});

describe("the cards' entrance", () => {
  const main = () => document.querySelector("[data-entrance] > [data-card='main']");

  it("comes again with another period, not when the same one is read again", async () => {
    const { client } = open("/rewind/2025");
    await waitFor(() => {
      expect(main()).toBeInTheDocument();
    });
    const first = main();
    useRewind({ main: { ...rewind().main, plays: 4321 } });
    await client.refetchQueries({ queryKey: ["stats", "rewind", "period"] });
    expect(await screen.findByText("4,321")).toBeInTheDocument();
    expect(main()).toBe(first);
    await userEvent.keyboard("{ArrowLeft}");
    await waitFor(() => {
      expect(address()).toBe("/rewind/2024");
      expect(main()).toBeInTheDocument();
    });
    expect(main()).not.toBe(first);
  });
});

describe("quick steps through the periods", () => {
  // A row of periods, each opened at a time in ms, and what the last one is like.
  async function steps(...opened: [at: number, title: string][]) {
    setMotion({ count: "900ms", quick: "1000ms" });
    let ms = 0;
    vi.spyOn(performance, "now").mockImplementation(() => ms);
    open("/rewind/2025");
    await screen.findByRole("region", { name: "In numbers" });
    for (const [at, title] of opened) {
      ms = at;
      const step = title === "2024" ? /^Previous/ : /^Next/;
      await userEvent.click(screen.getByRole("link", { name: step }));
      expect(await screen.findByRole("heading", { level: 1, name: title })).toBeVisible();
      await screen.findByRole("region", { name: "In numbers" });
    }
    return {
      entrance: document.querySelector("[data-entrance]")?.getAttribute("data-entrance"),
      counting: document.querySelectorAll("[data-counting]").length > 0,
    };
  }

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("come in and count one at a time", async () => {
    frames();
    expect(await steps([5000, "2024"])).toEqual({ entrance: "in", counting: true });
  });

  it("are there at once within a second", async () => {
    const { asked } = frames();
    expect(await steps([600, "2024"])).toEqual({ entrance: "done", counting: false });
    expect(asked()).toBe(0); // nothing of the one before goes on
  });

  it("come in again after a pause", async () => {
    frames();
    expect(await steps([600, "2024"], [2000, "2025"])).toEqual({ entrance: "in", counting: true });
  });
});

describe("a period without cards", () => {
  const links = () =>
    within(screen.getByRole("main"))
      .getAllByRole("link")
      .filter((a) => a.closest("nav") === null)
      .map((a) => [a.textContent, a.getAttribute("href")]);
  // Nothing is asked for that has nothing to show.
  const unasked = () => {
    server.use(
      http.get("/api/rewind/:period", () => {
        throw new Error("asked for the period");
      }),
    );
  };

  it("without listens leads to the nearest with some", async () => {
    unasked();
    open("/rewind/2025-03");
    expect(await screen.findByRole("heading", { name: "No listens in March 2025" })).toBeVisible();
    expect(links()).toEqual([
      ["February 2025", "/rewind/2025-02"],
      ["April 2025", "/rewind/2025-04"],
    ]);
  });

  it("names a week in a sentence, and leads only where there is something", async () => {
    unasked();
    open("/rewind/2020-W10");
    expect(
      await screen.findByRole("heading", { name: "No listens in week 10, 2020" }),
    ).toBeVisible();
    expect(links()).toEqual([["Week 14, 2024", "/rewind/2024-W14"]]);
  });

  it("whose listens don't count any more says the same", async () => {
    useRewind({ main: { ...rewind().main, plays: 0 } });
    open("/rewind/2025");
    expect(await screen.findByRole("heading", { name: "No listens in 2025" })).toBeVisible();
  });

  it.each([
    ["2026", "Your 2026 Rewind opens on 25 December.", "2025", "2025"],
    ["2026-12", "December's Rewind is available on 1 January.", "2026-11", "November 2026"],
    [
      "2026-W50",
      "This week's Rewind is available on Monday, 14 December.",
      "2026-W49",
      "Week 49, 2026",
    ],
  ])("%s, upcoming, says when it opens", async (path, text, before, name) => {
    unasked();
    open(`/rewind/${path}`);
    expect(await screen.findByRole("heading", { name: text })).toBeVisible();
    expect(links()).toEqual([[name, `/rewind/${before}`]]);
  });

  it.each(["2010", "2030", "2025-03", "2025-W14", "all"])(
    "closed to a guest is refused alike, and not asked for (%s)",
    async (path) => {
      useSession("guest");
      useRewindPeriods(["year"]);
      unasked();
      open(`/rewind/${path}`);
      expect(
        await screen.findByRole("heading", { name: "This Rewind isn't available" }),
      ).toBeVisible();
      expect(links()).toEqual([["2025", "/rewind/2025"]]);
    },
  );

  it("the server's refusal says the same", async () => {
    useSession("guest");
    server.use(http.get("/api/rewind/:period", () => problem(403)));
    open("/rewind/2025");
    expect(
      await screen.findByRole("heading", { name: "This Rewind isn't available" }),
    ).toBeVisible();
  });

  it("while nothing was ever heard shows the first steps", async () => {
    const heard: string[] = [];
    useRewindPeriods(undefined, {
      year: { heard },
      month: { heard },
      week: { heard },
      "all-time": { heard },
    });
    open("/rewind/2025");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Import an export" })).toBeVisible();
  });

  // Listens there may be all the same: in the running month, or before the ones open to guests.
  it("a guest without a period with listens is told only of this one", async () => {
    useSession("guest");
    useRewindPeriods(["year", "month"], { year: { heard: [] }, month: { heard: [] } });
    unasked();
    open("/rewind/2025");
    expect(await screen.findByRole("heading", { name: "No listens in 2025" })).toBeVisible();
    expect(screen.queryByText("No listens yet")).toBeNull();
    expect(links()).toEqual([]);
  });

  it("a guest who may open all time is told when nothing was ever heard", async () => {
    useSession("guest");
    useRewindPeriods(["year", "all-time"], { year: { heard: [] }, "all-time": { heard: [] } });
    unasked();
    open("/rewind/2025");
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeVisible();
  });

  it("while no kind is open to guests says so", async () => {
    useSession("guest");
    useRewindPeriods([]);
    open("/rewind/2025");
    expect(await screen.findByRole("heading", { name: "Rewind isn't available" })).toBeVisible();
  });
});

describe("a period's address", () => {
  it.each(["2025-13", "2025-03-14", "nonsense"])("%s is no page", async (wrong) => {
    open(`/rewind/${wrong}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  });
});
