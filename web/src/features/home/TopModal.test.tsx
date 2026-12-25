import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router";

import type { Schemas } from "../../api/client";
import { AppRoutes } from "../../AppRoutes";
import { problem, useCharts, useViewer } from "../../test/handlers";
import { expectFullWidthArt } from "../../test/lead";
import { renderAt, resetTab, showTab } from "../../test/render";
import { server } from "../../test/server";
import { shownText } from "../../test/text";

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

// serveArtists answers the artists chart from total entries and records each request's query.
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

function Address() {
  const { search } = useLocation();
  return <output data-testid="address">{search}</output>;
}

function renderOverview(path: string) {
  return renderAt(
    path,
    <>
      <AppRoutes />
      <Address />
    </>,
  );
}

const address = () => screen.getByTestId("address").textContent;
const dialog = () => screen.getByRole("dialog");
const columns = () => [...dialog().querySelectorAll("ol")];

// docs/design.md ("Show more"): the top 25 in a large modal with URL state, columns 5 | 10 | 10.
describe("TopModal", () => {
  beforeEach(() => {
    useCharts();
  });

  it("opens from the address with the top 25 in columns 5 | 10 | 10, focus on the close button", async () => {
    const asked = serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    expect(await screen.findByRole("dialog", { name: "Top artists Last 30 days" })).toBeVisible();
    await within(dialog()).findByText("Artist 25");
    expect(asked).toContain("timeframe=last-30-days&limit=25&offset=0");
    const [first, second, third] = columns().map((ol) => within(ol).getAllByRole("listitem"));
    expect(first).toHaveLength(5);
    expect(first?.[0]).toHaveAttribute("data-lead", "true");
    expect(second).toHaveLength(10);
    expect(second?.[0]).toHaveTextContent("06");
    // docs/design.md ("Show more"): the dialog keeps the rank numbers, the artists' and albums' too.
    expect(shownText(first?.[1])).toMatch(/^02/);
    expect(first?.[0]?.querySelector("[data-rank]")).toHaveTextContent(/^01$/);
    expect(third).toHaveLength(10);
    expect(third?.at(-1)).toHaveTextContent("Artist 25");
    // docs/design.md (ranked rows): plays with their unit on every entry, the lead's too.
    expect(shownText(first?.[0])).toMatch(/999 plays$/);
    expect(shownText(third?.at(-1))).toMatch(/975 plays$/);
    expect(within(dialog()).getByRole("button", { name: "Close" })).toHaveFocus();
  });

  // docs/design.md ("Show more"): from 1024 px three equal columns of the body, a container whose width sets the
  // rows (index.css), so the three end level; the dialog --top-width wide (columns of 0.2832 × the overview's content,
  // less where the window's height asks), never wider than the window less 4 rem; from 1024 px the header a
  // fixed --top-head tall, which that width counts on (a touch screen's larger close button fits inside it), below
  // as tall as its padding and the button.
  it("gives the dialog three equal columns and a header of a known height", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    await within(await screen.findByRole("dialog")).findByText("Artist 25");
    const grid = columns()[0]?.parentElement;
    expect(grid).toHaveAttribute("data-top-columns");
    expect(grid).toHaveClass("lg:grid-cols-3");
    expect(grid?.closest(".overflow-y-auto")).toHaveClass("@container");
    expect(dialog()).toHaveAttribute("data-top-dialog");
    expect(dialog()).toHaveClass("lg:w-(--top-width)", "lg:max-w-[calc(100%-4rem)]");
    const header = within(dialog()).getByRole("heading").parentElement;
    expect(header).toHaveClass("lg:h-(--top-head)", "lg:py-0", "shrink-0");
    // Below 1024 px (one column, phones) as before: its padding around the close button.
    expect(header).toHaveClass("py-3");
    expect(header).not.toHaveClass("h-(--top-head)");
  });

  // docs/design.md ("Show more"): in one column (below 1024 px) ranks 6 and 16 keep the separator above them like every
  // other row; side by side they start their column, with none.
  it("keeps the separator above the rows that start a column, until the columns sit side by side", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    await within(await screen.findByRole("dialog")).findByText("Artist 25");
    const rows = within(dialog()).getAllByRole("listitem");
    expect(rows).toHaveLength(25);
    for (const [i, row] of rows.entries()) {
      if (i === 0) continue; // the lead tile
      expect(row, `rank ${String(i + 1)}`).toHaveClass("border-t");
      if (i === 5 || i === 15) {
        expect(row).toHaveClass("lg:border-t-0");
        expect(row).not.toHaveClass("first:border-t-0");
      } else {
        expect(row).not.toHaveClass("lg:border-t-0");
      }
    }
  });

  it("opens from Show more and closes with the close button, back in history, focus on Show more", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days");
    const more = await screen.findByRole("button", { name: "Show more top artists" });
    await userEvent.click(more);
    expect(await screen.findByRole("dialog", { name: /^Top artists/ })).toBeVisible();
    expect(address()).toBe("?timeframe=last-30-days&top=artists");
    await userEvent.click(within(dialog()).getByRole("button", { name: "Close" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(address()).toBe("?timeframe=last-30-days");
    expect(screen.getByRole("button", { name: "Show more top artists" })).toHaveFocus();
  });

  it("closes on Esc, removing the list from an address it was opened with", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    await screen.findByRole("dialog");
    const cancel = new Event("cancel", { cancelable: true });
    fireEvent(dialog(), cancel);
    expect(cancel.defaultPrevented).toBe(true);
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(address()).toBe("?timeframe=last-30-days");
  });

  it("closes on a click on the scrim, not on its content", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    await within(await screen.findByRole("dialog")).findByText("Artist 25");
    await userEvent.click(within(dialog()).getByText("Artist 7"));
    expect(dialog()).toBeVisible();
    await userEvent.click(dialog());
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  // A drag's click lands on what holds both its ends: the dialog, when it ends on the scrim.
  it("stays open when a press starts inside it and ends on the scrim", async () => {
    serveArtists(1204);
    renderOverview("/?timeframe=last-30-days&top=artists");
    const name = await within(await screen.findByRole("dialog")).findByText("Artist 7");
    fireEvent.mouseDown(name);
    fireEvent.mouseUp(dialog());
    fireEvent.click(dialog());
    expect(address()).toBe("?timeframe=last-30-days&top=artists");
    expect(dialog()).toBeVisible();
  });

  // docs/design.md ("Show more"): every list's #1 is the lead tile with its big picture, the tracks' too; on the
  // overview the tracks' #1 stays a row like the others.
  it("shows the tracks' #1 as the lead tile in the first column, unlike the overview's row", async () => {
    renderOverview("/?timeframe=last-30-days&top=tracks");
    expect(await screen.findByRole("dialog", { name: /^Top tracks/ })).toBeVisible();
    await waitFor(() => {
      expect(dialog().querySelectorAll("li").length).toBeGreaterThan(0);
    });
    const first = within(columns()[0] as HTMLElement).getAllByRole("listitem");
    expect(first[0]).toHaveAttribute("data-lead", "true");
    expectFullWidthArt(first[0]?.querySelector("[data-lead-art]"));
    expect(dialog().querySelectorAll("[data-lead]")).toHaveLength(1);
    const card = screen.getByRole("region", { name: "Top tracks", hidden: true });
    expect(card.querySelector("[data-lead]")).toBeNull();
  });

  it("holds the tracks' lead skeleton in the dialog while they load", async () => {
    server.use(http.get("/api/stats/top-tracks", () => new Promise<never>(() => undefined)));
    renderOverview("/?timeframe=last-30-days&top=tracks");
    await screen.findByRole("dialog");
    expect(dialog().querySelectorAll("[data-skeleton='top-lead']")).toHaveLength(1);
    expectFullWidthArt(dialog().querySelector("[data-lead-art]"));
    expect(dialog().querySelectorAll("[data-skeleton='top-row']")).toHaveLength(24);
  });

  it("removes a list the viewer may not open from the address", async () => {
    useViewer({ topListLimit: 10 });
    renderOverview("/?timeframe=last-30-days&top=artists");
    await waitFor(() => {
      expect(address()).toBe("?timeframe=last-30-days");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("removes a list that isn't one from the address", async () => {
    renderOverview("/?timeframe=last-30-days&top=genres");
    await waitFor(() => {
      expect(address()).toBe("?timeframe=last-30-days");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("holds the skeleton in the same places while the 25 load", async () => {
    server.use(http.get("/api/stats/top-artists", () => new Promise<never>(() => undefined)));
    renderOverview("/?timeframe=last-30-days&top=artists");
    await screen.findByRole("dialog");
    expect(within(dialog()).getByRole("status")).toHaveTextContent("Loading the top artists");
    expect(dialog().querySelectorAll("[data-skeleton='top-lead']")).toHaveLength(1);
    expect(dialog().querySelectorAll("[data-skeleton='top-row']")).toHaveLength(24);
    expect(dialog().querySelectorAll("[data-rank]")).toHaveLength(24); // the rows keep their rank's place
  });

  it("shows a failure inside the dialog with a retry", async () => {
    server.use(http.get("/api/stats/top-artists", () => problem(500)));
    renderOverview("/?timeframe=last-30-days&top=artists");
    await screen.findByRole("dialog");
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent("Something went wrong");
    expect(within(dialog()).getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("says when the timeframe has no plays", async () => {
    serveArtists(0);
    renderOverview("/?timeframe=last-30-days&top=artists");
    await screen.findByRole("dialog");
    expect(await within(dialog()).findByText("No plays in this timeframe.")).toBeInTheDocument();
  });

  it("shows covers, the lead tile's a large one, and tries a failed one again after a refresh", async () => {
    server.use(
      http.get("/api/stats/top-tracks", ({ request }) => {
        const limit = Number(new URL(request.url).searchParams.get("limit"));
        const tracks = Array.from({ length: limit }, (_, i) => ({
          ...artist(i + 1),
          name: `Song ${String(i + 1)}`,
          artist: { id: 1, name: "Solo" },
          credit: [],
          cover: { small: `/s/${String(i + 1)}`, large: `/l/${String(i + 1)}` },
        }));
        return HttpResponse.json({ timeframe: tf, total: 25, tracks });
      }),
    );
    renderOverview("/?timeframe=last-30-days&top=tracks");
    await screen.findByRole("dialog");
    await within(dialog()).findByText("Song 25");
    const covers = () => [...dialog().querySelectorAll("img")].map((i) => i.getAttribute("src"));
    const all = ["/l/1", ...Array.from({ length: 24 }, (_, i) => `/s/${String(i + 2)}`)];
    expect(covers()).toEqual(all);
    for (const img of [...dialog().querySelectorAll("img")].slice(0, 2)) fireEvent.error(img);
    expect(covers()).toEqual(all.slice(2));
    showTab(false);
    showTab(true);
    await waitFor(() => {
      expect(covers()).toEqual(all);
    });
    resetTab();
  });
});
