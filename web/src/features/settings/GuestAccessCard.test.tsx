import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { guestRewind, problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { rewindCards } from "../../test/rewindCards";
import { server } from "../../test/server";
import { renderStored } from "../../test/storedSettings";
import { GuestAccessCard } from "./GuestAccessCard";

// docs/design.md (Guest access, owner review of PR #12; ADR-0034): the overview's periods (rolling, so named), what guests may open in Rewind,
// then the revealing details. Guests get no calendar periods outside Rewind (ADR-0014 amendment 2026-12-29).
const OVERVIEW = ["Day", "Week", "Month", "Year", "All time", "Custom range"];

const group = (name: string) => screen.getByRole("group", { name });
const overview = (name: string) =>
  within(group("Overview periods")).getByRole("checkbox", { name });
const rewind = (name: string) => within(group("Rewind")).getByRole("checkbox", { name });
const back = (name: string) => within(group("Rewind")).getByRole("spinbutton", { name });
const detail = (name: string) => within(group("Revealing details")).getByRole("checkbox", { name });

const storedRewind = guestRewind({ allTime: true });

const access = (timeframes: string[], heatmap = false, showMore = false) =>
  settings({
    guestAccess: { timeframes: timeframes as never, heatmap, showMore, rewind: storedRewind },
  });

function captureSave() {
  const sent: unknown[] = [];
  server.use(
    http.put("/api/settings/guest-access", async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      sent.push(body);
      return HttpResponse.json(body);
    }),
  );
  return sent;
}

describe("GuestAccessCard", () => {
  it("has the overview's periods, Rewind, then the revealing details, the stored ones checked", () => {
    renderAt(
      "/settings",
      <GuestAccessCard settings={access(["last-365-days", "all-time"], true)} />,
    );
    const labels = (group: HTMLElement) =>
      Array.from(group.querySelectorAll("input[type=checkbox]")).map(
        (b) => (b as HTMLInputElement).labels?.[0]?.textContent,
      );
    expect(labels(group("Overview periods"))).toEqual(OVERVIEW);
    expect(screen.getAllByRole("group")).toHaveLength(3);
    expect(labels(group("Rewind"))).toEqual([
      "Year",
      "Every year",
      "Month",
      "Every month",
      "Week",
      "Every week",
      "All time",
      "Single days",
      "Listening habits",
    ]);
    expect(labels(group("Revealing details"))).toEqual(["Activity heatmap", "Show more (top 25)"]);
    expect(overview("Year")).toBeChecked(); // the last 365 days
    expect(overview("All time")).toBeChecked();
    expect(overview("Month")).not.toBeChecked(); // the last 30 days
    expect(detail("Activity heatmap")).toBeChecked();
    expect(detail("Show more (top 25)")).not.toBeChecked();
  });

  it("hints what each choice reveals or means", () => {
    renderAt("/settings", <GuestAccessCard settings={access([])} />);
    for (const box of [overview("Day"), overview("Week")])
      expect(box).toHaveAccessibleDescription("Reveals daily listening habits.");
    for (const box of [overview("Month"), overview("Year"), overview("All time")])
      expect(box).not.toHaveAccessibleDescription();
    expect(overview("Day")).toHaveAccessibleName("Day");
    expect(overview("Custom range")).toHaveAccessibleDescription(
      "A guest's range covers whole calendar months, however far back: Rewind's limits don't apply to it.",
    );
    expect(detail("Activity heatmap")).toHaveAccessibleDescription(
      "Shows plays per day, so it reveals daily listening habits.",
    );
    expect(detail("Show more (top 25)")).toHaveAccessibleDescription(
      "Without it a guest sees at most 10 entries per top list.",
    );
    expect(group("Overview periods")).toHaveAccessibleDescription(
      "Day, Week, Month and Year are the last 24 hours, 7, 30 and 365 days.",
    );
  });

  // ADR-0012 (amendment 2026-12-20): an accepted limit, which the settings say.
  it("says that turning off Day doesn't keep a single day secret", () => {
    renderAt("/settings", <GuestAccessCard settings={access([])} />);
    expect(
      within(group("Overview periods")).getByText(
        "Turning off Day removes that period for guests, but a single day's activity can still be worked out by comparing other periods.",
      ),
    ).toBeVisible();
  });

  it("saves the periods with the details, in one request", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time"])} />);
    await userEvent.click(overview("Week"));
    await userEvent.click(overview("Custom range"));
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(detail("Show more (top 25)"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    expect(await screen.findByText("Guest access saved.")).toBeInTheDocument();
    expect(sent).toEqual([
      {
        timeframes: ["last-7-days", "all-time", "custom"],
        heatmap: true,
        showMore: true,
        rewind: storedRewind,
      },
    ]);
  });

  it("starts from the defaults until the settings load", () => {
    renderAt("/settings", <GuestAccessCard />);
    expect(overview("Month")).toBeChecked();
    expect(overview("Year")).toBeChecked();
    expect(overview("All time")).toBeChecked();
    expect(overview("Day")).not.toBeChecked();
    expect(overview("Week")).not.toBeChecked();
    expect(overview("Custom range")).not.toBeChecked();
    expect(detail("Activity heatmap")).toBeChecked();
    expect(detail("Show more (top 25)")).not.toBeChecked();
  });

  it("stops saying saved once a choice changes again", async () => {
    captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "last-30-days"])} />);
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(overview("Month"));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(detail("Activity heatmap"));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("keeps Save disabled while a save is on its way, even if a choice changes", async () => {
    server.use(http.put("/api/settings/guest-access", () => new Promise<never>(() => undefined)));
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "last-30-days"])} />);
    const button = screen.getByRole("button", { name: "Save guest access" });
    await userEvent.click(button);
    expect(button).toBeDisabled();
    await userEvent.click(overview("Month"));
    expect(button).toBeDisabled();
  });

  it("doesn't say saved when a choice changed while the save was on its way", async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    server.use(
      http.put("/api/settings/guest-access", async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        await held;
        return HttpResponse.json(body);
      }),
    );
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "last-24-hours"])} />);
    const button = screen.getByRole("button", { name: "Save guest access" });
    await userEvent.click(button);
    await userEvent.click(overview("Day"));
    release();
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("turns the heatmap off", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["custom"], true)} />);
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["custom"], heatmap: false, showMore: false, rewind: storedRewind },
    ]);
  });

  it("keeps the stored show more when another choice is saved", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["custom"], true, true)} />);
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["custom"], heatmap: false, showMore: true, rewind: storedRewind },
    ]);
  });

  it("says guests see no statistics on the overview when none of its periods is chosen", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time"])} />);
    const warning = "Guests see no statistics on the overview.";
    expect(screen.queryByText(warning)).toBeNull();
    await userEvent.click(overview("All time"));
    expect(within(group("Overview periods")).getByText(warning)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: [], heatmap: false, showMore: false, rewind: storedRewind },
    ]);
  });

  it("turns show more on and off", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["custom"], true, true)} />);
    await userEvent.click(detail("Show more (top 25)"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["custom"], heatmap: true, showMore: false, rewind: storedRewind },
    ]);
  });

  describe("Rewind", () => {
    const stored = (over: Parameters<typeof guestRewind>[0]) =>
      settings({
        guestAccess: {
          timeframes: ["all-time"],
          heatmap: true,
          showMore: false,
          rewind: guestRewind(over),
        },
      });
    const save = () => userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    const WARNING =
      "A shorter period reaches further back than a longer one, so guests can work out most of a longer period they can't open.";

    it("shows what is stored", () => {
      renderAt(
        "/settings",
        <GuestAccessCard
          settings={stored({
            year: { enabled: true, unlimited: true, lookback: 5 },
            month: { enabled: true, unlimited: false, lookback: 24 },
            singleDays: true,
          })}
        />,
      );
      expect(rewind("Year")).toBeChecked();
      expect(rewind("Every year")).toBeChecked();
      expect(back("Years back")).toHaveValue(5);
      expect(back("Years back")).toBeDisabled(); // every year is open
      expect(rewind("Every month")).not.toBeChecked();
      expect(back("Months back")).toHaveValue(24);
      expect(back("Months back")).toBeEnabled();
      expect(rewind("Week")).not.toBeChecked();
      expect(rewind("Every week")).toBeDisabled(); // the kind is off
      expect(back("Weeks back")).toBeDisabled();
      expect(rewind("All time")).not.toBeChecked();
      expect(rewind("Single days")).toBeChecked();
      expect(rewind("Listening habits")).not.toBeChecked();
    });

    it("says so while both cards of the listening habits are off for everyone", () => {
      renderAt(
        "/settings",
        <GuestAccessCard
          settings={settings({ rewindCards: rewindCards(["clock", "weekdays"]) })}
        />,
      );
      expect(rewind("Listening habits")).toHaveAccessibleDescription(
        "Plays per hour and per weekday. Both cards are switched off in Rewind, so guests see neither.",
      );
      expect(rewind("Listening habits")).toBeEnabled(); // still a choice, for when a card is on again
      expect(within(group("Rewind")).getByRole("link", { name: "Rewind" })).toHaveAttribute(
        "href",
        "/settings/rewind",
      );
    });

    it.each([[[]], [["clock"]], [["weekdays", "topDays"]]] as const)(
      "says nothing of it while one is on (off: %j)",
      (off) => {
        renderAt(
          "/settings",
          <GuestAccessCard settings={settings({ rewindCards: rewindCards([...off]) })} />,
        );
        expect(rewind("Listening habits")).toHaveAccessibleDescription(
          "Plays per hour and per weekday.",
        );
        expect(within(group("Rewind")).queryByRole("link")).toBeNull();
      },
    );

    it("hints what each choice means", () => {
      renderAt("/settings", <GuestAccessCard settings={stored({})} />);
      expect(group("Rewind")).toHaveAccessibleDescription(
        "The newest period that is over, and as many before it as you choose; 0 is only the newest one. A year opens on 25 December.",
      );
      expect(rewind("Single days")).toHaveAccessibleDescription(
        "Plays per day, the top days, the longest streak, and exact dates. Turning it off hides these views, not every way to work out a single day.",
      );
      expect(rewind("Listening habits")).toHaveAccessibleDescription(
        "Plays per hour and per weekday.",
      );
    });

    it("saves its choices in the one request", async () => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={stored({})} />);
      await userEvent.clear(back("Years back"));
      await userEvent.type(back("Years back"), "0");
      await userEvent.click(rewind("Month"));
      await userEvent.click(rewind("Week"));
      await userEvent.click(rewind("Every week"));
      await userEvent.click(rewind("All time"));
      await userEvent.click(rewind("Single days"));
      await userEvent.click(rewind("Listening habits"));
      await save();
      await screen.findByText("Guest access saved.");
      expect(sent).toEqual([
        {
          timeframes: ["all-time"],
          heatmap: true,
          showMore: false,
          rewind: {
            year: { enabled: true, unlimited: false, lookback: 0 },
            month: { enabled: false, unlimited: false, lookback: 12 },
            week: { enabled: true, unlimited: true, lookback: 4 },
            allTime: true,
            singleDays: true,
            listeningHabits: true,
          },
        },
      ]);
      await userEvent.type(back("Years back"), "1");
      expect(screen.queryByText("Guest access saved.")).toBeNull();
    });

    it.each(["", "-1", "1.5", "1000"])("doesn't send %j as a number of periods", async (value) => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={stored({})} />);
      await userEvent.clear(back("Years back"));
      if (value) await userEvent.type(back("Years back"), value);
      await save();
      expect(back("Years back")).toBeInvalid();
      expect(sent).toEqual([]);
    });

    // A number field takes these too: what it accepts is what is saved.
    it.each([
      ["1.0", 1],
      ["0007", 7],
      ["1e2", 100],
    ])("saves %s as the number it is", async (text, lookback) => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={stored({})} />);
      await userEvent.clear(back("Months back"));
      await userEvent.type(back("Months back"), text);
      await save();
      await screen.findByText("Guest access saved.");
      expect(sent).toMatchObject([{ rewind: { month: { enabled: true, lookback } } }]);
    });

    it("keeps the stored number of a kind whose field was emptied, then turned off", async () => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={stored({})} />);
      await userEvent.clear(back("Months back"));
      await userEvent.click(rewind("Month"));
      await save();
      await screen.findByText("Guest access saved.");
      expect(sent).toMatchObject([{ rewind: { month: { enabled: false, lookback: 12 } } }]);
    });

    const kind = (enabled: boolean, lookback: number, unlimited = false) => ({
      enabled,
      unlimited,
      lookback,
    });
    it.each([
      ["the defaults", {}, false],
      ["months as far back as years", { month: kind(true, 60) }, false],
      ["months further back than years", { month: kind(true, 61) }, true],
      ["every month but not every year", { month: kind(true, 0, true) }, true],
      [
        "every month and every year",
        { year: kind(true, 0, true), month: kind(true, 0, true) },
        false,
      ],
      ["months without years", { year: kind(false, 5) }, true],
      ["weeks as far back as a year", { year: kind(true, 1), week: kind(true, 52) }, false],
      ["weeks further back than months", { week: kind(true, 53) }, true],
      ["further back, but turned off", { month: kind(false, 100), week: kind(false, 999) }, false],
    ] as const)("warns when a finer kind reaches further back: %s", (_, over, warns) => {
      renderAt("/settings", <GuestAccessCard settings={stored(over)} />);
      expect(within(group("Rewind")).queryByText(WARNING) !== null).toBe(warns);
    });

    it("saves despite the warning", async () => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={stored({ month: kind(true, 61) })} />);
      expect(screen.getByText(WARNING)).toBeVisible();
      await save();
      await screen.findByText("Guest access saved.");
      expect(sent).toHaveLength(1);
    });

    it("starts from the defaults, disabled, until the settings load", () => {
      renderAt("/settings", <GuestAccessCard />);
      expect(rewind("Year")).toBeChecked();
      expect(rewind("Year")).toBeDisabled();
      expect(back("Years back")).toHaveValue(5);
      expect(back("Years back")).toBeDisabled();
      expect(back("Months back")).toHaveValue(12);
      expect(rewind("Week")).not.toBeChecked();
      expect(back("Weeks back")).toHaveValue(4);
      expect(rewind("Single days")).toBeDisabled();
    });
  });

  // Another tab or device: what it stored shows, and a save here doesn't undo it (#155).
  describe("as the settings change elsewhere", () => {
    type Access = Schemas["GuestAccess"];
    const save = () => userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    const start: Access = {
      timeframes: ["last-30-days", "all-time"],
      heatmap: true,
      showMore: false,
      rewind: guestRewind({ singleDays: true }),
    };

    // show renders the card with start, and stores what is saved. hold, if given, is waited for before a save is answered.
    function show(hold?: Promise<void>) {
      const sent: Access[] = [];
      const page = renderStored((s) => <GuestAccessCard settings={s} />, { guestAccess: start });
      server.use(
        http.put("/api/settings/guest-access", async ({ request }) => {
          const body = (await request.json()) as Access;
          sent.push(body);
          await hold;
          page.store({ guestAccess: body });
          return HttpResponse.json(body);
        }),
      );
      return { ...page, sent };
    }

    it("follows what is stored, and keeps the choices that aren't saved yet", async () => {
      const { elsewhere, sent } = show();
      await userEvent.click(overview("Custom range"));
      await userEvent.click(detail("Show more (top 25)"));
      await userEvent.clear(back("Months back"));
      await userEvent.type(back("Months back"), "3");
      const changed: Access = {
        timeframes: ["all-time"],
        heatmap: false,
        showMore: false,
        rewind: guestRewind({
          year: { enabled: true, unlimited: false, lookback: 1 },
          month: { enabled: true, unlimited: false, lookback: 6 },
          week: { enabled: true, unlimited: true, lookback: 4 },
          singleDays: false,
        }),
      };
      await elsewhere({ guestAccess: changed });
      await waitFor(() => {
        expect(rewind("Single days")).not.toBeChecked();
      });
      expect(overview("Month")).not.toBeChecked();
      expect(detail("Activity heatmap")).not.toBeChecked();
      expect(back("Years back")).toHaveValue(1);
      expect(rewind("Week")).toBeChecked();
      expect(rewind("Every week")).toBeChecked();
      expect(overview("Custom range")).toBeChecked();
      expect(detail("Show more (top 25)")).toBeChecked();
      expect(back("Months back")).toHaveValue(3);
      await save();
      await screen.findByText("Guest access saved.");
      expect(sent).toEqual([
        {
          timeframes: ["all-time", "custom"],
          heatmap: false,
          showMore: true,
          rewind: { ...changed.rewind, month: { enabled: true, unlimited: false, lookback: 3 } },
        },
      ]);
      // Saved, they are choices no more: the next change elsewhere shows too.
      await elsewhere({ guestAccess: start });
      await waitFor(() => {
        expect(overview("Custom range")).not.toBeChecked();
      });
      expect(detail("Show more (top 25)")).not.toBeChecked();
      expect(back("Months back")).toHaveValue(12);
      expect(rewind("Single days")).toBeChecked();
    });

    it("keeps a choice made while a save is running", async () => {
      let release: () => void = () => undefined;
      show(
        new Promise<void>((r) => {
          release = r;
        }),
      );
      await userEvent.click(overview("Week"));
      await userEvent.click(rewind("Single days"));
      await save();
      await userEvent.click(rewind("Single days")); // on again, as it is stored until the save is done
      await userEvent.type(back("Years back"), "0"); // 50
      release();
      await waitFor(() => {
        expect(screen.getByRole("button", { name: "Save guest access" })).toBeEnabled();
      });
      expect(overview("Week")).toBeChecked();
      expect(rewind("Single days")).toBeChecked();
      expect(back("Years back")).toHaveValue(50);
      expect(screen.queryByText("Guest access saved.")).toBeNull();
    });

    it("doesn't open to guests what was closed elsewhere after a save here failed", async () => {
      let release: () => void = () => undefined;
      const held = new Promise<void>((r) => {
        release = r;
      });
      const { elsewhere } = show();
      server.use(
        http.put("/api/settings/guest-access", async () => {
          await held;
          return problem(500);
        }),
      );
      await userEvent.click(detail("Activity heatmap"));
      await save();
      await userEvent.click(detail("Activity heatmap")); // on again, as it is stored
      release();
      await screen.findByRole("alert");
      await elsewhere({ guestAccess: { ...start, heatmap: false } });
      await waitFor(() => {
        expect(detail("Activity heatmap")).not.toBeChecked();
      });
    });

    it("shows the number that was saved in place of a text that couldn't be sent", async () => {
      show();
      await userEvent.clear(back("Months back"));
      await userEvent.click(rewind("Month"));
      await save();
      await screen.findByText("Guest access saved.");
      expect(back("Months back")).toHaveValue(12);
    });
  });

  it("shows the admin a failure with its request id", async () => {
    server.use(http.put("/api/settings/guest-access", () => problem(500)));
    renderAt("/settings", <GuestAccessCard settings={settings()} />, "admin");
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings", <GuestAccessCard />);
    expect(overview("All time")).toBeDisabled();
    expect(detail("Activity heatmap")).toBeDisabled();
    expect(detail("Show more (top 25)")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Save guest access" })).toBeDisabled();
    // The card is put in anew when they are there, which would close an open help.
    const help = screen.getAllByRole("button", { name: /^Help: / });
    expect(help).toHaveLength(4);
    for (const button of help) expect(button).toBeDisabled();
  });

  // docs/design.md (Guest access): what a setting shows guests, explained with the real cards and made-up numbers.
  describe("help", () => {
    const EXAMPLE = "Example with made-up numbers";
    async function openHelp(about: string) {
      await userEvent.click(screen.getByRole("button", { name: `Help: ${about}` }));
      return within(screen.getByRole("dialog", { name: about }));
    }

    it("shows single days as Rewind does", async () => {
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      const help = await openHelp("Single days");
      const example = within(help.getByRole("figure", { name: EXAMPLE }));
      const days = within(example.getByRole("region", { name: "Plays by day" }));
      expect(days.getAllByRole("option")).toHaveLength(31);
      const top = within(example.getByRole("region", { name: "Top days" }));
      // The two cards tell of the same month.
      const [first] = top.getAllByRole("listitem");
      expect(first).toHaveTextContent("Sat, 22 Mar 2025118 plays");
      expect(days.getByRole("option", { selected: true })).toHaveAccessibleName(
        "Sat, 22 Mar 2025: 118 plays",
      );
      expect(example.getByRole("region", { name: "Top days" })).toHaveTextContent("20 days");
    });

    // ADR-0034: guests read the running week or month too, so "only what they may open" would say less than they see.
    it("says which dates guests read without single days", async () => {
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      const help = await openHelp("Single days");
      expect(help.getByText(/^Without it/)).toHaveTextContent(
        "Without it, these cards are left out, and guests read a date only as its week or month, or not at all, by what they may open. " +
          "The running week or month is named too: on its first day, that is the exact day. " +
          "Guests may still work out other single days by comparing dates and periods.",
      );
    });

    it("shows listening habits as Rewind does", async () => {
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      const help = await openHelp("Listening habits");
      const example = within(help.getByRole("figure", { name: EXAMPLE }));
      const plays = (card: string) =>
        within(example.getByRole("region", { name: card }))
          .getAllByRole("option")
          .map((o) => Number(/: ([\d,]+) play/.exec(o.getAttribute("aria-label") ?? "")?.[1]));
      const clock = plays("Listening clock");
      const weekdays = plays("Weekdays");
      expect(clock).toHaveLength(24);
      expect(weekdays).toHaveLength(7);
      const sum = (n: number[]) => n.reduce((a, b) => a + b, 0);
      expect(sum(clock)).toBe(sum(weekdays));
    });

    it("shows the activity heatmap as the overview does", async () => {
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      const help = await openHelp("Activity heatmap");
      const example = within(help.getByRole("figure", { name: EXAMPLE }));
      const card = within(example.getByRole("region", { name: "Activity" }));
      const levels = card.getAllByRole("gridcell").map((d) => d.getAttribute("data-level"));
      expect(new Set(levels)).toEqual(new Set(["0", "1", "2", "3", "4"]));
      expect(card.getByText("Current streak · 5 days")).toBeVisible();
      expect(card.queryByRole("button")).toBeNull(); // its days open nothing
    });

    it("explains Show more in words", async () => {
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      const help = await openHelp("Show more (top 25)");
      expect(help.getByText("18 covers instead of 9", { exact: false })).toBeVisible();
      expect(help.queryByRole("figure")).toBeNull();
    });

    it("keeps the choices that aren't saved yet, and saves nothing", async () => {
      const sent = captureSave();
      renderAt("/settings", <GuestAccessCard settings={access([])} />);
      await userEvent.click(rewind("Single days"));
      const help = await openHelp("Single days");
      await userEvent.click(help.getByRole("button", { name: "Close" }));
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(rewind("Single days")).toBeChecked();
      expect(sent).toEqual([]);
    });
  });
});
