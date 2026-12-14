import { screen, within } from "@testing-library/react";
import { useState } from "react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { problem } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import type { Timeframe } from "../../timeframes";
import { initials, TopList } from "./TopList";

const month: Timeframe = { kind: "month", anchor: "2026-12" };
const tf = { kind: "month", first: "2026-12-01", last: "2026-12-31" } as const;

function artist(rank: number): Schemas["ArtistEntry"] {
  return { rank, id: rank, name: `Artist ${String(rank)}`, plays: 1000 - rank, durationMs: 0 };
}

// serveArtists answers the chart's pages from total artists, and records each request's query.
function serveArtists(total: number) {
  const asked: string[] = [];
  server.use(
    http.get("/api/stats/top-artists", ({ request }) => {
      const q = new URL(request.url).searchParams;
      asked.push(q.toString());
      const offset = Number(q.get("offset") ?? 0);
      const limit = Number(q.get("limit") ?? 50);
      const artists = Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) =>
        artist(offset + i + 1),
      );
      return HttpResponse.json({ timeframe: tf, total, artists });
    }),
  );
  return asked;
}

const card = (name: string) => screen.getByRole("region", { name });

describe("TopList", () => {
  it("shows the artists' lead tile and nine rows, and a link to the full chart", async () => {
    const asked = serveArtists(1204);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    expect(await within(region).findByText("Artist 1")).toBeInTheDocument();
    expect(asked).toEqual(["timeframe=month&anchor=2026-12&limit=10&offset=0"]);
    const items = within(region).getAllByRole("listitem");
    expect(items).toHaveLength(10);
    expect(items[0]).toHaveAttribute("data-lead", "true");
    expect(items[0]).toHaveTextContent("Artist 1");
    expect(items[0]).toHaveTextContent("999 plays");
    expect(items[1]).toHaveTextContent("02");
    expect(items[1]).toHaveTextContent("Artist 2");
    expect(within(region).getByRole("link", { name: "View all artists" })).toHaveAttribute(
      "href",
      "/top/artists?timeframe=month&anchor=2026-12",
    );
  });

  it("shows ten track rows with their credits, else the artist", async () => {
    server.use(
      http.get("/api/stats/top-tracks", () =>
        HttpResponse.json({
          timeframe: tf,
          total: 2,
          tracks: [
            {
              rank: 1,
              id: 1,
              name: "Good Life",
              plays: 124,
              durationMs: 0,
              artist: { id: 9, name: "OneRepublic" },
              credit: [
                { id: 9, name: "OneRepublic" },
                { id: 10, name: "Guest" },
              ],
            },
            {
              rank: 2,
              id: 2,
              name: "Untitled track",
              plays: 3,
              durationMs: 0,
              artist: { id: 11, name: "Solo" },
              credit: [],
            },
          ],
        }),
      ),
    );
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const region = card("Top tracks");
    const items = await within(region).findAllByRole("listitem");
    expect(items[0]).not.toHaveAttribute("data-lead");
    expect(items[0]).toHaveTextContent("Good Life");
    expect(items[0]).toHaveTextContent("OneRepublic, Guest");
    expect(items[1]).toHaveTextContent("Solo");
    expect(within(region).queryByRole("link", { name: /View all/ })).toBeNull();
    expect(within(region).queryByRole("button", { name: "Show more" })).toBeNull();
  });

  it("shows an album's album artist", async () => {
    server.use(
      http.get("/api/stats/top-releases", () =>
        HttpResponse.json({
          timeframe: tf,
          total: 1,
          releases: [
            {
              rank: 1,
              id: 1,
              name: "Waking Up",
              plays: 50,
              durationMs: 0,
              artist: { id: 9, name: "OneRepublic" },
              compilation: false,
            },
          ],
        }),
      ),
    );
    renderAt("/", <TopList kind="albums" timeframe={month} />);
    const lead = (await within(card("Top albums")).findAllByRole("listitem"))[0];
    expect(lead).toHaveTextContent("Waking Up");
    expect(lead).toHaveTextContent("OneRepublic");
  });

  it("shows entries 11 to 50 in place, moves focus to the 11th and says how many show", async () => {
    const asked = serveArtists(1204);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    await userEvent.click(within(region).getByRole("button", { name: "Show more" }));
    expect(await within(region).findByText("Artist 50")).toBeInTheDocument();
    expect(asked).toContain("timeframe=month&anchor=2026-12&limit=40&offset=10");
    const items = within(region).getAllByRole("listitem");
    expect(items).toHaveLength(50);
    expect(items[10]).toHaveFocus();
    expect(within(region).getByRole("status")).toHaveTextContent("Showing 50 of 1,204 artists");
    const less = within(region).getByRole("button", { name: "Show less" });
    await userEvent.click(less);
    expect(within(region).getAllByRole("listitem")).toHaveLength(10);
    expect(within(region).getByRole("button", { name: "Show more" })).toHaveFocus();
    expect(within(region).getByRole("status")).toHaveTextContent("Showing 10 of 1,204 artists");

    // Again, with the entries already loaded: focus moves to the 11th all the same.
    await userEvent.click(within(region).getByRole("button", { name: "Show more" }));
    expect(within(region).getAllByRole("listitem")[10]).toHaveFocus();
  });

  it("starts collapsed and silent in each timeframe it moves to, even one it showed more of", async () => {
    serveArtists(1204);
    function Switcher() {
      const [tf, setTf] = useState<Timeframe>(month);
      return (
        <>
          <button
            type="button"
            onClick={() => {
              setTf({
                kind: "month",
                anchor: tf.kind === "month" && tf.anchor === "2026-12" ? "2026-11" : "2026-12",
              });
            }}
          >
            Switch
          </button>
          <TopList kind="artists" timeframe={tf} />
        </>
      );
    }
    renderAt("/", <Switcher />);
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    await userEvent.click(within(region).getByRole("button", { name: "Show more" }));
    expect(await within(region).findByText("Artist 50")).toBeInTheDocument();
    await userEvent.click(within(region).getByRole("button", { name: "Show less" }));

    await userEvent.click(screen.getByRole("button", { name: "Switch" })); // November
    await within(region).findByText("Artist 1");
    expect(within(region).getAllByRole("listitem")).toHaveLength(10);
    expect(within(region).getByRole("status")).toBeEmptyDOMElement();

    await userEvent.click(within(region).getByRole("button", { name: "Show more" }));
    expect(await within(region).findByText("Artist 50")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Switch" })); // December again
    expect(within(region).getAllByRole("listitem")).toHaveLength(10);
    expect(within(region).getByRole("status")).toBeEmptyDOMElement();
  });

  it("shows only what the chart has beyond ten, with skeleton rows while it loads", async () => {
    serveArtists(13);
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    server.use(
      http.get("/api/stats/top-artists", async () => {
        await held;
        return HttpResponse.json({ timeframe: tf, total: 13, artists: [11, 12, 13].map(artist) });
      }),
    );
    await userEvent.click(within(region).getByRole("button", { name: "Show more" }));
    expect(region.querySelectorAll("[data-skeleton='top-row']")).toHaveLength(3);
    release();
    expect(await within(region).findByText("Artist 13")).toBeInTheDocument();
    expect(within(region).getAllByRole("listitem")).toHaveLength(13);
  });

  it("says when the timeframe has no plays", async () => {
    serveArtists(0);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    expect(await screen.findByText("No plays in this timeframe.")).toBeInTheDocument();
  });

  it("shows a failure in the card with a retry", async () => {
    server.use(http.get("/api/stats/top-artists", () => problem(500)));
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    expect(await within(region).findByRole("alert")).toHaveTextContent("Something went wrong");
    expect(within(region).getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("is ten skeleton rows while it loads", () => {
    server.use(http.get("/api/stats/top-artists", () => new Promise<never>(() => undefined)));
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    expect(within(region).getByRole("status")).toHaveTextContent("Loading the top artists");
    expect(region.querySelectorAll("[data-skeleton='top-lead']")).toHaveLength(1);
    expect(region.querySelectorAll("[data-skeleton='top-row']")).toHaveLength(9);
  });
});

describe("initials", () => {
  it("are the first letters of the first two words", () => {
    expect(initials("OneRepublic")).toBe("O");
    expect(initials("the national")).toBe("TN");
    expect(initials("  Daft   Punk Live ")).toBe("DP");
    expect(initials("ÉMILIE simon")).toBe("ÉS");
    expect(initials("(feat.)")).toBe("(");
    expect(initials("")).toBe("");
  });
});
