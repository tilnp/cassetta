import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { settingsKey } from "../../api/settings";
import { problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { rewindCards } from "../../test/rewindCards";
import { server } from "../../test/server";
import { CARDS } from "../rewind/pack";
import { RewindCardsCard } from "./RewindCardsCard";

type Card = Schemas["RewindCard"];

const box = (name: string) => screen.getByRole("checkbox", { name });
const save = () => screen.getByRole("button", { name: "Save cards" });

// saves answers each save with the cards as the server would, and records what was sent.
function saves() {
  const sent: unknown[] = [];
  server.use(
    http.put("/api/settings/rewind-cards", async ({ request }) => {
      const body = (await request.json()) as { off: Card[] };
      sent.push(body);
      return HttpResponse.json(rewindCards(body.off));
    }),
  );
  return sent;
}

// render shows the card with these settings, which are in the cache too, as on the page.
function show(over: Partial<Schemas["Settings"]> = {}) {
  const shown = renderAt(
    "/settings/rewind",
    <RewindCardsCard settings={settings(over)} />,
    "admin",
  );
  shown.client.setQueryData(settingsKey, settings(over));
  return shown;
}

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
          "Top artists",
          "Cover wall",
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
    expect(within(card).getByRole("link", { name: "Guest access" })).toHaveAttribute(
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

  it("is disabled while the settings load", () => {
    renderAt("/settings/rewind", <RewindCardsCard />);
    for (const b of screen.getAllByRole("checkbox")) expect(b).toBeDisabled();
    expect(save()).toBeDisabled();
  });
});
