import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";

import type { Schemas } from "../../api/client";
import { sessionKey } from "../../api/session";
import { settingsKey, useSettings } from "../../api/settings";
import { problem, settings } from "../../test/handlers";
import { renderAt, testQueryClient } from "../../test/render";
import { rewindCards } from "../../test/rewindCards";
import { server } from "../../test/server";
import { CARDS } from "../rewind/pack";
import { RewindCardsCard } from "./RewindCardsCard";

type Card = Schemas["RewindCard"];

const box = (name: string) => screen.getByRole("checkbox", { name });
const save = () => screen.getByRole("button", { name: "Save cards" });

// stored are the settings on the server.
let stored: Schemas["Settings"];

// saves answers each save with the cards as the server would, stores them, and records what was sent.
function saves() {
  const sent: unknown[] = [];
  server.use(
    http.put("/api/settings/rewind-cards", async ({ request }) => {
      const body = (await request.json()) as { off: Card[] };
      sent.push(body);
      stored = { ...stored, rewindCards: rewindCards(body.off) };
      return HttpResponse.json(stored.rewindCards);
    }),
  );
  return sent;
}

function Page() {
  return <RewindCardsCard settings={useSettings().data} />;
}

// show shows the card as on the page: with these settings, which were read before and are read again after a save.
function show(over: Partial<Schemas["Settings"]> = {}) {
  stored = settings(over);
  server.use(http.get("/api/settings", () => HttpResponse.json(stored)));
  const client = testQueryClient();
  client.setQueryData(sessionKey, { role: "admin" });
  client.setQueryData(settingsKey, stored);
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/settings/rewind"]}>
        <Page />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { client };
}

// row is what is said of a card: all that is beside and under its checkbox.
function row(name: string): HTMLElement {
  const el = box(name).closest<HTMLElement>("[data-row]");
  if (!el) throw new Error(`no row of ${name}`);
  return el;
}

const periods = (name: string) =>
  within(within(row(name)).getByRole("list", { name: `Periods with ${name}` }))
    .getAllByRole("listitem")
    .map((li) => li.textContent);

describe("RewindCardsCard", () => {
  it("lists every card but the main one once, in groups, those that are off unticked", () => {
    show({ rewindCards: rewindCards(["duo", "clock"]) });
    const groups = screen.getAllByRole("group").map((g) => [
      g.getAttribute("aria-label") ?? g.querySelector("legend")?.textContent,
      within(g)
        .getAllByRole("checkbox")
        .map((c) => (c as HTMLInputElement).labels?.[0]?.textContent),
    ]);
    expect(groups).toEqual([
      [
        "Most played",
        [
          "Cover wall",
          "Top artists",
          "Top tracks",
          "Top albums",
          "On repeat",
          "Loyal favourites",
          "Best duo",
          "Deep dives",
        ],
      ],
      ["Over time", ["Plays by day, month or year", "Listening clock", "Weekdays", "Top days"]],
      ["What changed", ["New discoveries", "Climbers and fallers", "Comebacks", "Diversity"]],
      [
        "Milestones",
        ["Your milestones", "Artist milestones", "Album milestones", "Track milestones"],
      ],
      ["Records", ["Longest session", "Biggest binge", "Bookends"]],
    ]);
    const boxes = screen.getAllByRole("checkbox");
    expect(boxes).toHaveLength(CARDS.length - 1);
    expect(boxes.filter((b) => !(b as HTMLInputElement).checked)).toEqual([
      box("Best duo"),
      box("Listening clock"),
    ]);
  });

  it("says what switching a card off does, and what stays", () => {
    show();
    const card = screen.getByRole("region", { name: "Cards on Rewind" });
    expect(card).toHaveTextContent(/for you and for guests/);
    expect(card).toHaveTextContent(/removes the card, not the information/);
    expect(card).toHaveTextContent(/"In numbers" is always shown/);
    const intro = screen.getByText(/decides what guests may see/);
    expect(within(intro).getByRole("link", { name: "Guest access" })).toHaveAttribute(
      "href",
      "/settings/guest-access",
    );
  });

  it("saves the whole list of cards that are off, and drops the Rewinds read before", async () => {
    const sent = saves();
    const { client } = show({ rewindCards: rewindCards(["duo"]) });
    const rewind = ["stats", "rewind", "period", "2025"];
    const artists = ["stats", "artists", { timeframe: "all-time" }, 5, 0];
    client.setQueryData(rewind, { period: {}, main: {} });
    client.setQueryData(artists, { total: 0, rows: [] });
    await userEvent.click(box("Best duo"));
    await userEvent.click(box("Weekdays"));
    await userEvent.click(box("Top artists"));
    await userEvent.click(save());
    expect(await screen.findByText("Cards saved.")).toHaveAttribute("role", "status");
    expect(sent).toEqual([{ off: ["topArtists", "weekdays"] }]);
    expect(client.getQueryData(settingsKey)).toEqual(
      settings({ rewindCards: rewindCards(["topArtists", "weekdays"]) }),
    );
    expect(client.getQueryData(rewind)).toBeUndefined();
    expect(client.getQueryData(artists)).toBeDefined();
    await userEvent.click(box("Weekdays"));
    expect(screen.queryByText("Cards saved.")).toBeNull();
  });

  it("switches every card on again with an empty list", async () => {
    const sent = saves();
    show({ rewindCards: rewindCards(["duo"]) });
    await userEvent.click(box("Best duo"));
    await userEvent.click(save());
    await screen.findByText("Cards saved.");
    expect(sent).toEqual([{ off: [] }]);
  });

  // Another tab or device: what it stored shows, and a save here doesn't undo it.
  it("follows what is stored, and keeps the choices that aren't saved yet", async () => {
    const sent = saves();
    const { client } = show({ rewindCards: rewindCards(["clock"]) });
    await userEvent.click(box("Best duo"));
    await userEvent.click(box("Listening clock"));
    stored = { ...stored, rewindCards: rewindCards(["clock", "session"]) };
    await act(() => client.invalidateQueries({ queryKey: settingsKey }));
    await waitFor(() => {
      expect(box("Longest session")).not.toBeChecked();
    });
    expect(box("Best duo")).not.toBeChecked();
    expect(box("Listening clock")).toBeChecked();
    await userEvent.click(save());
    await screen.findByText("Cards saved.");
    expect(sent).toEqual([{ off: ["duo", "session"] }]);
    // Saved, they are choices no more: the next change elsewhere shows too.
    stored = { ...stored, rewindCards: rewindCards([]) };
    await act(() => client.invalidateQueries({ queryKey: settingsKey }));
    await waitFor(() => {
      expect(box("Best duo")).toBeChecked();
    });
    expect(box("Longest session")).toBeChecked();
  });

  it("has no choice left of a card that was switched there and back", async () => {
    const sent = saves();
    const { client } = show();
    await userEvent.click(box("Best duo"));
    await userEvent.click(box("Best duo"));
    stored = { ...stored, rewindCards: rewindCards(["duo"]) };
    await act(() => client.invalidateQueries({ queryKey: settingsKey }));
    await waitFor(() => {
      expect(box("Best duo")).not.toBeChecked();
    });
    await userEvent.click(save());
    await screen.findByText("Cards saved.");
    expect(sent).toEqual([{ off: ["duo"] }]);
  });

  it("keeps a choice made while a save is running", async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    show();
    server.use(
      http.put("/api/settings/rewind-cards", async () => {
        await held;
        stored = { ...stored, rewindCards: rewindCards(["duo", "clock"]) };
        return HttpResponse.json(stored.rewindCards);
      }),
    );
    await userEvent.click(box("Best duo"));
    await userEvent.click(box("Listening clock"));
    await userEvent.click(save());
    await userEvent.click(box("Best duo")); // on again
    await userEvent.click(box("Weekdays"));
    release();
    await waitFor(() => {
      expect(save()).toBeEnabled();
    });
    expect(box("Best duo")).toBeChecked();
    expect(box("Weekdays")).not.toBeChecked();
    expect(box("Listening clock")).not.toBeChecked();
    expect(screen.queryByText("Cards saved.")).toBeNull();
  });

  it("can't be saved twice at once, and shows a failure with its request id", async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    server.use(
      http.put("/api/settings/rewind-cards", async () => {
        await held;
        return problem(500);
      }),
    );
    const { client } = show();
    await userEvent.click(box("Diversity"));
    await userEvent.click(save());
    expect(save()).toBeDisabled();
    release();
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    await waitFor(() => {
      expect(save()).toBeEnabled();
    });
    expect(box("Diversity")).not.toBeChecked(); // the choice stays, to be tried again
    expect(client.getQueryData(settingsKey)).toEqual(settings());
    expect(screen.queryByText("Cards saved.")).toBeNull();
  });

  it("names the periods each card is on, as the server has them, with nothing to press", () => {
    show();
    expect(periods("Listening clock")).toEqual(["Week", "Month", "Year", "All time"]);
    expect(periods("Weekdays")).toEqual(["Month", "Year", "All time"]);
    expect(periods("New discoveries")).toEqual(["Week", "Month", "Year"]);
    expect(periods("Bookends")).toEqual(["Year", "All time"]);
    expect(periods("Plays by day, month or year")).toEqual([
      "Week: by day",
      "Month: by day",
      "Year: by month",
      "All time: by year",
    ]);
    const list = screen.getByRole("list", { name: "Periods with Weekdays" });
    expect(list.querySelector("button, a, input, [role], [tabindex]")).toBeNull();
  });

  it("follows the server's periods, not a copy of them", () => {
    const cards = rewindCards().map((c) =>
      c.card === "duo" ? { ...c, periods: c.periods.slice(3) } : c,
    );
    show({ rewindCards: cards });
    expect(periods("Best duo")).toEqual(["All time"]);
  });

  // What a row says of guests, and whether it links to the guest access: only where a switch there hides the card, or a part of it.
  const NONE = {
    week: "period-closed",
    month: "period-closed",
    year: "period-closed",
    "all-time": "period-closed",
  } as const;
  it.each([
    ["Top albums", "Guests: Month and Year", false], // merely missing in a closed period
    ["Top artists", "Guests: Month and Year, without exact dates (Single days is off)", true],
    ["Cover wall", "Guests: Month and Year, at most 9 covers (Show more is off)", true],
    ["Plays by day, month or year", "Guests: Year. Not in Month, Single days is off", true],
    ["Listening clock", "Guests: not shown, Listening habits is off", true],
    ["Weekdays", "Guests: not shown, Listening habits is off", true],
    ["Top days", "Guests: not shown, Single days is off", true],
    ["Loyal favourites", "Guests: Year", false],
    ["Bookends", "Never shown to guests", false],
  ])("says what guests get of %s: %s", (name, status, linked) => {
    show();
    const link = within(row(name)).queryByRole("link", { name: "Guest access" });
    expect(box(name)).toHaveAccessibleDescription(linked ? `${status} · Guest access` : status);
    if (linked) expect(link).toHaveAttribute("href", "/settings/guest-access");
    else expect(link).toBeNull();
  });

  // The date of "On repeat" is a week, so guests who may open weeks can read it, the running one too: "without exact dates" would say less than they see.
  it("says that guests read the week of On repeat only if it is open to them or still running", () => {
    show({
      rewindCards: rewindCards([], { onRepeat: { year: "closed-weeks", month: "closed-weeks" } }),
    });
    expect(box("On repeat")).toHaveAccessibleDescription(
      "Guests: Month and Year, the week only if it is open to guests or still running (Single days is off) · Guest access",
    );
  });

  it.each([
    ["every period open", { duo: "shown" }, "Guests: Week, Month, Year and All time", false],
    ["none open", { duo: NONE }, "Guests: not shown, none of its periods is open to them", true],
  ] as const)("says it with %s", (_, guests, status, linked) => {
    show({ rewindCards: rewindCards([], guests) });
    expect(box("Best duo")).toHaveAccessibleDescription(
      linked ? `${status} · Guest access` : status,
    );
  });

  it.each([
    [
      { week: "shown", month: "shown", year: "months-closed", "all-time": "years-closed" },
      "Guests: Week and Month. Not in Year, Month is off. Not in All time, Year is off",
    ],
    [
      { week: "single-days-off", month: "single-days-off", year: "shown", "all-time": "shown" },
      "Guests: Year and All time. Not in Week and Month, Single days is off",
    ],
    [
      {
        week: "period-closed",
        month: "period-closed",
        year: "months-closed",
        "all-time": "period-closed",
      },
      "Guests: not shown, Month is off",
    ],
    [
      {
        week: "single-days-off",
        month: "period-closed",
        year: "months-closed",
        "all-time": "period-closed",
      },
      "Guests: not shown. Not in Week, Single days is off. Not in Year, Month is off",
    ],
  ] as const)("says which version of the plays guests miss: %o", (breakdown, status) => {
    show({ rewindCards: rewindCards([], { breakdown }) });
    expect(box("Plays by day, month or year")).toHaveAccessibleDescription(
      `${status} · Guest access`,
    );
  });

  it("says of a card that is off only that, as soon as it is unticked", async () => {
    show({ rewindCards: rewindCards(["bookends"]) });
    expect(box("Bookends")).toHaveAccessibleDescription("Off for you and guests");
    await userEvent.click(box("Listening clock"));
    expect(box("Listening clock")).toHaveAccessibleDescription("Off for you and guests");
    expect(within(row("Listening clock")).queryByRole("link")).toBeNull();
    await userEvent.click(box("Bookends"));
    expect(box("Bookends")).toHaveAccessibleDescription("Never shown to guests");
  });

  it("says that there is no cover wall while covers are off", async () => {
    show({ coverArt: { enabled: false } });
    expect(box("Cover wall")).toHaveAccessibleDescription("Not shown, Cover art is off");
    expect(within(row("Cover wall")).queryByRole("link")).toBeNull();
    expect(box("Top albums")).toHaveAccessibleDescription("Guests: Month and Year");
    await userEvent.click(box("Cover wall"));
    expect(box("Cover wall")).toHaveAccessibleDescription("Off for you and guests");
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings/rewind", <RewindCardsCard />);
    for (const b of screen.getAllByRole("checkbox")) expect(b).toBeDisabled();
    expect(save()).toBeDisabled();
  });
});
