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

describe("another period while the numbers count", () => {
  const PLAYS: Record<string, number> = { "2025": 1234, "2024": 987, "2025-12": 88 };
  const numbers = () => screen.findByRole("region", { name: "In numbers" });
  const drawn = () => [...document.querySelectorAll("[data-count]")];
  const between = (all: Element[]) => all.map((e) => e.getAttribute("data-count"));
  const final = (title: string, plays: number) =>
    waitFor(async () => {
      expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(title);
      expect(await numbers()).toHaveTextContent(plays.toLocaleString("en"));
    });
  const comesIn = () =>
    document.querySelector("[data-entrance]")?.getAttribute("data-entrance") === "in";
  const step = (name: RegExp) => userEvent.click(screen.getByRole("link", { name }));

  beforeEach(() => {
    setMotion({ enter: "180ms", count: "900ms", "card-step": "30ms" });
    server.use(
      http.get("/api/rewind/:period", ({ params }) => {
        const own = rewind();
        return HttpResponse.json({
          ...own,
          main: { ...own.main, plays: PLAYS[String(params["period"])] ?? 1 },
        });
      }),
    );
  });

  it("comes in and counts from 0 to its own numbers", async () => {
    const { run, asked } = frames();
    open("/rewind/2025");
    await numbers();
    run(0);
    run(300);
    const before = drawn();
    expect(before.length).toBeGreaterThan(0);
    const left = between(before);

    await step(/^Previous/);
    await final("2024", 987);
    expect(comesIn()).toBe(true);
    expect(drawn()).toHaveLength(before.length);
    expect(new Set(between(drawn()))).toEqual(new Set(["0"]));
    run(310);
    run(760);
    expect(between(drawn())[0]).toBe("863"); // half the time: 7/8 of it
    expect(between(before)).toEqual(left); // the one before has stopped
    run(1210);
    expect(drawn()).toEqual([]);
    expect(asked()).toBe(0);
    expect(await numbers()).toHaveTextContent("987");
  });

  it("is the only one that moves after many quick steps: buttons, keys, another kind, one that is loaded", async () => {
    const { run, asked } = frames();
    open("/rewind/2025");
    await numbers();
    run(0);
    const gone: Element[] = [];
    let at = 0;
    const next = async (go: () => Promise<unknown>, title: string, plays: number) => {
      run((at += 100));
      const before = drawn();
      expect(before.length).toBeGreaterThan(0);
      gone.push(...before);
      await go();
      await final(title, plays);
      expect(comesIn()).toBe(true);
      expect(new Set(between(drawn()))).toEqual(new Set(["0"]));
      expect(asked()).toBe(1);
    };
    await next(() => step(/^Previous/), "2024", 987);
    await next(() => step(/^Next/), "2025", 1234); // loaded already
    await next(() => userEvent.keyboard("{Shift>}{ArrowLeft}{/Shift}"), "December 2025", 88);
    await next(() => userEvent.keyboard("{Shift>}{ArrowRight}{/Shift}"), "2025", 1234);
    await next(() => userEvent.keyboard("{ArrowLeft}"), "2024", 987);
    const left = between(gone);
    expect(gone.filter((e) => e.isConnected)).toEqual([]);
    run((at += 10));
    run((at += 450));
    expect(between(gone)).toEqual(left);
    expect(between(drawn())[0]).toBe("863");
    run(at + 450);
    expect(drawn()).toEqual([]);
    expect(asked()).toBe(0);
  });

  it("doesn't count again when its numbers are read again", async () => {
    const { run } = frames();
    const { client } = open("/rewind/2025");
    await numbers();
    run(0);
    run(900);
    expect(drawn()).toEqual([]);
    PLAYS["2025"] = 1235;
    await client.refetchQueries({ queryKey: ["stats"] });
    PLAYS["2025"] = 1234;
    await final("2025", 1235);
    expect(drawn()).toEqual([]);
  });

  it("is there at once where nothing may move", async () => {
    setMotion({ enter: "0ms", count: "0ms", "card-step": "0ms" });
    open("/rewind/2025");
    await numbers();
    await step(/^Previous/);
    await final("2024", 987);
    expect(document.querySelector("[data-counting]")).toBeNull();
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
