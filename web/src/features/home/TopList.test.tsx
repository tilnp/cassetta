import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router";

import type { Schemas } from "../../api/client";
import { problem, useViewer } from "../../test/handlers";
import { renderAt, resetTab, showTab } from "../../test/render";
import { server } from "../../test/server";
import { shownText } from "../../test/text";
import type { Timeframe } from "../../timeframes";
import { initials, TopList } from "./TopList";
import { expectFullWidthArt } from "../../test/lead";

const month: Timeframe = { kind: "last-30-days" };
const tf = { kind: "last-30-days", first: "2026-11-14", last: "2026-12-13" } as const;

function artist(rank: number): Schemas["ArtistEntry"] {
  return {
    rank,
    id: rank,
    name: `Artist ${String(rank)}`,
    plays: 1000 - rank,
    durationMs: 0,
    cover: null,
  };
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

function Address() {
  const { search } = useLocation();
  return <output data-testid="address">{search}</output>;
}

describe("TopList", () => {
  it("shows the artists' lead tile and four rows", async () => {
    const asked = serveArtists(1204);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    expect(await within(region).findByText("Artist 1")).toBeInTheDocument();
    expect(asked).toEqual(["timeframe=last-30-days&limit=5&offset=0"]);
    const items = within(region).getAllByRole("listitem");
    expect(items).toHaveLength(5);
    expect(items[0]).toHaveAttribute("data-lead", "true");
    expect(items[0]).toHaveTextContent("Artist 1");
    expect(items[0]).toHaveTextContent("999 plays");
    // docs/design.md (ranked rows): the unit is shown on every entry, not only announced.
    expect(shownText(items[0])).toMatch(/999 plays$/);
    expect(shownText(items[4])).toMatch(/995 plays$/);
    expect(items[1]).toHaveTextContent("Artist 2");
    // docs/design.md (ranked rows): on the overview only the top tracks show rank numbers, not even to screen readers.
    expect(region.querySelectorAll("[data-rank]")).toHaveLength(0);
    expect(shownText(items[1])).toBe("A2Artist 2998 plays"); // the initials, the name, the plays
    // docs/design.md (Lead entry, layout A): the name and plays sit over the square art, not on a band below it.
    const art = items[0]?.querySelector("[data-lead-art]");
    expectFullWidthArt(art);
    expect(art?.querySelector("[data-lead-text]")).toHaveTextContent("Artist 1999 plays");
    expect(within(region).queryByRole("link", { name: /View all/ })).toBeNull();
  });

  it("shows ten track rows with their credits, else the artist", async () => {
    const asked: string[] = [];
    server.use(
      http.get("/api/stats/top-tracks", ({ request }) => {
        asked.push(new URL(request.url).searchParams.toString());
        return HttpResponse.json({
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
              plays: 1,
              durationMs: 0,
              artist: { id: 11, name: "Solo" },
              credit: [],
            },
          ],
        });
      }),
    );
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const region = card("Top tracks");
    const items = await within(region).findAllByRole("listitem");
    expect(asked).toEqual(["timeframe=last-30-days&limit=10&offset=0"]);
    expect(items[0]).not.toHaveAttribute("data-lead");
    expect(items[0]).toHaveTextContent("Good Life");
    expect(items[0]?.querySelector("[data-rank]")).toHaveTextContent(/^01$/);
    expect(shownText(items[1])).toMatch(/^02/);
    expect(items[0]).toHaveTextContent("OneRepublic, Guest");
    expect(items[1]).toHaveTextContent("Solo");
    expect(shownText(items[0])).toMatch(/124 plays$/);
    expect(shownText(items[1])).toMatch(/Solo1 play$/);
    expect(within(region).queryByRole("button", { name: /^Show more/ })).toBeNull();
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
    expect(shownText(lead)).toMatch(/50 plays$/);
    expect(lead?.querySelector("[data-rank]")).toBeNull();
  });

  // docs/design.md (ranked rows, Lead entry): a name or sub-line too long for its line keeps one line with an
  // ellipsis (CSS, the text itself whole), its full text in `title` for the hover and in the list item's text for
  // screen readers; the lead tile's overlaid text too.
  it("cuts a long name with an ellipsis, its full text in the title and the accessible text", async () => {
    const long = (n: number) => ({
      rank: n,
      id: n,
      name: `A Very Long Album Title Number ${String(n)} (Deluxe Anniversary Remaster With Bonus Tracks)`,
      plays: 60 - n,
      durationMs: 0,
      artist: {
        id: n,
        name: `The Extremely Long Named Orchestra and Choir of Somewhere ${String(n)}`,
      },
      compilation: false,
    });
    server.use(
      http.get("/api/stats/top-releases", () =>
        HttpResponse.json({ timeframe: tf, total: 2, releases: [long(1), long(2)] }),
      ),
    );
    renderAt("/", <TopList kind="albums" timeframe={month} />);
    const items = await within(card("Top albums")).findAllByRole("listitem");
    expect(items).toHaveLength(2);
    for (const [i, item] of items.entries()) {
      const { name, artist } = long(i + 1);
      for (const text of [name, artist.name]) {
        const line = within(item).getByText(text);
        expect(line, text).toHaveClass("truncate");
        expect(line, text).toHaveAttribute("title", text);
        expect(item, text).toHaveTextContent(text);
      }
    }
    expect(items[0]).toHaveAttribute("data-lead", "true");
  });

  // docs/design.md ("Show more"): a header button, when the list has more than it shows and the viewer may load the
  // top 25; it opens the top 25 by putting the list in the address, keeping the timeframe.
  it("has a Show more button in its header that puts the list in the address", async () => {
    serveArtists(1204);
    renderAt(
      "/?timeframe=last-30-days",
      <>
        <TopList kind="artists" timeframe={month} />
        <Address />
      </>,
    );
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    const more = await within(region).findByRole("button", { name: "Show more top artists" });
    expect(more).toHaveTextContent(/^Show more top artists$/);
    expect(more.closest("ol")).toBeNull(); // in the header, not under the list
    await userEvent.click(more);
    expect(screen.getByTestId("address")).toHaveTextContent("?timeframe=last-30-days&top=artists");
  });

  it("has no Show more when the list shows all it has", async () => {
    serveArtists(5);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 5");
    expect(within(region).queryByRole("button", { name: /^Show more/ })).toBeNull();
  });

  it("has no Show more for a viewer capped below 25", async () => {
    useViewer({ topListLimit: 10 });
    serveArtists(1204);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    // The viewer has answered (the button would show by now), and still no button.
    await new Promise((r) => setTimeout(r, 50));
    expect(within(region).queryByRole("button", { name: /^Show more/ })).toBeNull();
  });

  // Question 47: a rolling timeframe moves at midnight, and a scheduled sync's listens arrive while the page stays open.
  it("shows the new day's list without a reload", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      serveArtists(1);
      renderAt("/", <TopList kind="artists" timeframe={month} />);
      await screen.findByText("Artist 1");
      server.use(
        http.get("/api/stats/top-artists", () =>
          HttpResponse.json({
            timeframe: { ...tf, first: "2026-11-15", last: "2026-12-14" },
            total: 1,
            artists: [{ ...artist(1), id: 2, name: "Heard after midnight" }],
          }),
        ),
      );
      await act(() => vi.advanceTimersByTimeAsync(15 * 60_000));
      expect(await screen.findByText("Heard after midnight")).toBeInTheDocument();
      expect(screen.queryByText("Artist 1")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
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

  it("is the lead skeleton and four rows while the artists load, ten rows for the tracks", () => {
    server.use(http.get("/api/stats/top-artists", () => new Promise<never>(() => undefined)));
    server.use(http.get("/api/stats/top-tracks", () => new Promise<never>(() => undefined)));
    renderAt(
      "/",
      <>
        <TopList kind="artists" timeframe={month} />
        <TopList kind="tracks" timeframe={month} />
      </>,
    );
    const artists = card("Top artists");
    expect(within(artists).getByRole("status")).toHaveTextContent("Loading the top artists");
    expect(artists.querySelectorAll("[data-skeleton='top-lead']")).toHaveLength(1);
    expectFullWidthArt(
      artists.querySelector("[data-skeleton='top-lead']")?.closest("[data-lead-art]"),
    );
    expect(artists.querySelectorAll("[data-skeleton='top-row']")).toHaveLength(4);
    expect(artists.querySelectorAll("[data-rank]")).toHaveLength(0);
    const tracks = card("Top tracks");
    expect(tracks.querySelectorAll("[data-skeleton='top-lead']")).toHaveLength(0);
    expect(tracks.querySelectorAll("[data-skeleton='top-row']")).toHaveLength(10);
    expect(tracks.querySelectorAll("[data-rank]")).toHaveLength(10);
  });
});

// docs/design.md (Ranked list rows, Lead entry): a row is exactly one --row tall, its border inside, so a column of rows
// has a known length and the lists end level.
describe("row height", () => {
  const ROW = "h-[var(--row,3rem)]";

  it("is one --row for every row, its skeleton too", async () => {
    serveArtists(1204);
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 2");
    const rows = within(region).getAllByRole("listitem").slice(1);
    expect(rows).toHaveLength(4);
    for (const row of rows) {
      expect(row).toHaveClass(ROW);
      expect(row.className).not.toMatch(/min-h-|py-/);
    }
  });

  it("is one --row for the skeleton's rows", () => {
    server.use(http.get("/api/stats/top-tracks", () => new Promise<never>(() => undefined)));
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const rows = card("Top tracks").querySelectorAll("[data-skeleton='top-row']");
    expect(rows).toHaveLength(10);
    for (const s of rows) {
      const row = s.closest("li");
      expect(row).toHaveClass(ROW);
      expect(row?.className).not.toMatch(/min-h-|py-/);
    }
  });
});

// docs/design.md (Ranked list rows, "Show more"): a row's parts are the overview's sizes everywhere (rank 12 px in
// 20 px, name 14 px, sub-line, plays and initials 13 px, gap 12 px, padding 4 px); only the thumbnail takes
// --row-art, which the dialog's columns set from 1024 px (46 px), the overview's 40 px its fallback.
describe("row parts", () => {
  const ART = "size-[var(--row-art,2.5rem)]";

  it("are the overview's sizes, the thumbnail from --row-art", async () => {
    const track = (rank: number) => ({
      rank,
      id: rank,
      name: `Track ${String(rank)}`,
      plays: 10 - rank,
      durationMs: 0,
      artist: { id: 9, name: "Artist" },
      credit: [{ id: 9, name: "Artist" }],
    });
    server.use(
      http.get("/api/stats/top-tracks", () =>
        HttpResponse.json({ timeframe: tf, total: 2, tracks: [track(1), track(2)] }),
      ),
    );
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const region = card("Top tracks");
    await within(region).findByText("Track 2");
    const row = within(region).getAllByRole("listitem")[1];
    if (!row) throw new Error("no row");
    expect(row).toHaveClass("gap-3", "px-1");
    const [rank, art, text, count] = Array.from(row.children);
    expect(rank).toHaveClass("w-5", "text-[0.75rem]");
    expect(art).toHaveClass(ART, "rounded-sm", "text-[0.8125rem]");
    const [name, sub] = Array.from(text?.children ?? []);
    expect(name).toHaveClass("text-sm");
    expect(sub).toHaveClass("text-[0.8125rem]");
    expect(count).toHaveClass("text-[0.8125rem]");
    expect(row.outerHTML).not.toMatch(/--row-rem/);
  });

  it("are the same in the skeleton's rows", () => {
    server.use(http.get("/api/stats/top-tracks", () => new Promise<never>(() => undefined)));
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const art = card("Top tracks").querySelector("[data-skeleton='top-row']");
    const row = art?.closest("li");
    expect(row).toHaveClass("gap-3", "px-1");
    expect(row?.querySelector("[data-rank]")).toHaveClass("w-5");
    expect(art).toHaveClass(ART, "rounded-sm");
    const [name, sub] = Array.from(art?.nextElementSibling?.children ?? []);
    expect(name).toHaveClass("h-3.5");
    expect(sub).toHaveClass("h-3");
    expect(row?.lastElementChild).toHaveClass("h-3", "w-8");
    expect(row?.outerHTML).not.toMatch(/--row-rem/);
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

describe("covers (ADR-0022)", () => {
  // serveCovers answers with three tracks: the first two have covers, the third none. It returns how often it was asked.
  function serveCovers(sig: () => string = () => "s") {
    const asked = { times: 0 };
    server.use(
      http.get("/api/stats/top-tracks", () => {
        asked.times++;
        return HttpResponse.json({
          timeframe: tf,
          total: 3,
          tracks: [1, 2, 3].map((id) => ({
            rank: id,
            id,
            name: `Song ${String(id)}`,
            plays: 10 - id,
            durationMs: 0,
            artist: { id: 9, name: "Solo" },
            credit: [],
            cover:
              id === 3
                ? null
                : {
                    small: `/api/art/track/${String(id)}?size=small&cover=c&sig=${sig()}`,
                    large: `/api/art/track/${String(id)}?size=large&cover=c&sig=${sig()}`,
                  },
          })),
        });
      }),
    );
    return asked;
  }
  const items = async () => {
    const region = card("Top tracks");
    await within(region).findByText("Song 1");
    return within(region).getAllByRole("listitem");
  };
  const refresh = async (asked: { times: number }) => {
    const before = asked.times;
    showTab(false);
    showTab(true);
    await waitFor(() => {
      expect(asked.times).toBe(before + 1);
    });
  };
  afterEach(resetTab);

  it("loads a row's small cover lazily over its initials, and shows it once loaded", async () => {
    serveCovers();
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const [first, , third] = await items();
    const img = first?.querySelector("img");
    if (!img) throw new Error("no cover");
    expect(img).toHaveAttribute("src", "/api/art/track/1?size=small&cover=c&sig=s");
    expect(img).toHaveAttribute("loading", "lazy");
    expect(img).toHaveAttribute("alt", ""); // the name is beside it
    expect(img).toHaveClass("opacity-0", "transition-opacity");
    expect(first).toHaveTextContent("S1");
    fireEvent.load(img);
    expect(img).toHaveClass("opacity-100");
    expect(img).not.toHaveClass("opacity-0");
    expect(third?.querySelector("img")).toBeNull(); // cover: null
    expect(third).toHaveTextContent("S3");
  });

  it("keeps the initials when a cover fails, and tries again after the next refresh", async () => {
    const asked = serveCovers();
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const [first, second] = await items();
    const loaded = second?.querySelector("img");
    if (!first || !loaded) throw new Error("no cover");
    fireEvent.load(loaded);
    const failing = first.querySelector("img");
    if (!failing) throw new Error("no cover");
    fireEvent.error(failing);
    expect(first.querySelector("img")).toBeNull();
    expect(first).toHaveTextContent("S1");
    await refresh(asked);
    await waitFor(() => {
      expect(first.querySelector("img")).not.toBeNull();
    });
    expect(first.querySelector("img")).toHaveClass("opacity-0");
    expect(second?.querySelector("img")).toBe(loaded); // a shown cover stays as it is
    expect(loaded).toHaveClass("opacity-100");
  });

  it("loads another address when an entry's cover changes", async () => {
    let sig = "old";
    const asked = serveCovers(() => sig);
    renderAt("/", <TopList kind="tracks" timeframe={month} />);
    const [first] = await items();
    const old = first?.querySelector("img");
    if (!first || !old) throw new Error("no cover");
    fireEvent.load(old);
    sig = "new";
    await refresh(asked);
    await waitFor(() => {
      expect(first.querySelector("img")?.getAttribute("src")).toMatch(/sig=new$/);
    });
    expect(first.querySelector("img")).toHaveClass("opacity-0");
  });

  it("shows the lead tile's large cover under its text", async () => {
    server.use(
      http.get("/api/stats/top-artists", () =>
        HttpResponse.json({
          timeframe: tf,
          total: 2,
          artists: [1, 2].map((id) => ({
            ...artist(id),
            cover: { small: `/s/${String(id)}`, large: `/l/${String(id)}` },
          })),
        }),
      ),
    );
    renderAt("/", <TopList kind="artists" timeframe={month} />);
    const region = card("Top artists");
    await within(region).findByText("Artist 1");
    const [lead, row] = within(region).getAllByRole("listitem");
    const img = lead?.querySelector("[data-lead-art] img");
    expect(img).toHaveAttribute("src", "/l/1");
    expect(img).toHaveClass("object-cover", "size-full");
    const text = lead?.querySelector("[data-lead-text]");
    if (!img || !text) throw new Error("no lead tile");
    expect(img.compareDocumentPosition(text)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(row?.querySelector("img")).toHaveAttribute("src", "/s/2");
  });
});
