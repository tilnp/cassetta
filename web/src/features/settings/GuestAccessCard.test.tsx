import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { guestRewind, problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { GuestAccessCard } from "./GuestAccessCard";

// docs/design.md (Guest access, owner review of PR #12): the overview's periods (rolling, so named), Rewind's
// calendar periods, then the revealing details.
const OVERVIEW = ["Day", "Week", "Month", "Year", "All time", "Custom range"];
const REWIND = ["Year", "Month", "Week", "Day"];

const group = (name: string) => screen.getByRole("group", { name });
const overview = (name: string) =>
  within(group("Overview periods")).getByRole("checkbox", { name });
const rewind = (name: string) => within(group("Rewind periods")).getByRole("checkbox", { name });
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
  it("has the overview's periods, Rewind's, then the revealing details, the stored ones checked", () => {
    renderAt(
      "/settings",
      <GuestAccessCard settings={access(["last-365-days", "all-time", "month"], true)} />,
    );
    const labels = (group: HTMLElement) =>
      Array.from(group.querySelectorAll("input[type=checkbox]")).map(
        (b) => (b as HTMLInputElement).labels?.[0]?.textContent,
      );
    expect(labels(group("Overview periods"))).toEqual(OVERVIEW);
    expect(labels(group("Rewind periods"))).toEqual(REWIND);
    expect(labels(group("Revealing details"))).toEqual(["Activity heatmap", "Show more (top 25)"]);
    expect(overview("Year")).toBeChecked(); // the last 365 days
    expect(overview("All time")).toBeChecked();
    expect(overview("Month")).not.toBeChecked(); // the last 30 days
    expect(rewind("Month")).toBeChecked(); // a calendar month
    expect(rewind("Year")).not.toBeChecked();
    expect(detail("Activity heatmap")).toBeChecked();
    expect(detail("Show more (top 25)")).not.toBeChecked();
  });

  it("hints what each choice reveals or means", () => {
    renderAt("/settings", <GuestAccessCard settings={access([])} />);
    for (const box of [overview("Day"), overview("Week"), rewind("Week"), rewind("Day")])
      expect(box).toHaveAccessibleDescription("Reveals daily listening habits.");
    for (const box of [overview("Month"), overview("Year"), overview("All time"), rewind("Year")])
      expect(box).not.toHaveAccessibleDescription();
    expect(overview("Day")).toHaveAccessibleName("Day");
    expect(overview("Custom range")).toHaveAccessibleDescription(
      "A guest's range covers whole calendar months.",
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
    expect(group("Rewind periods")).toHaveAccessibleDescription("Calendar periods, for Rewind.");
  });

  // ADR-0012 (amendment 2026-12-20): an accepted limit, which the settings say.
  it("says that turning off Day doesn't keep a single day secret", () => {
    renderAt("/settings", <GuestAccessCard settings={access([])} />);
    expect(
      screen.getByText(
        "Turning off Day removes that period for guests, but a single day's activity can still be worked out by comparing other periods.",
      ),
    ).toBeVisible();
  });

  it("saves the kinds in the API's order with the details, in one request", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time"])} />);
    await userEvent.click(overview("Week"));
    await userEvent.click(rewind("Week"));
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(detail("Show more (top 25)"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    expect(await screen.findByText("Guest access saved.")).toBeInTheDocument();
    expect(sent).toEqual([
      {
        timeframes: ["last-7-days", "week", "all-time"],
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
    expect(rewind("Year")).toBeChecked();
    expect(rewind("Month")).toBeChecked();
    expect(rewind("Week")).not.toBeChecked();
    expect(detail("Activity heatmap")).toBeChecked();
    expect(detail("Show more (top 25)")).not.toBeChecked();
  });

  it("stops saying saved once a choice changes again", async () => {
    captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "month"])} />);
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(rewind("Month"));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(detail("Activity heatmap"));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("keeps Save disabled while a save is on its way, even if a choice changes", async () => {
    server.use(http.put("/api/settings/guest-access", () => new Promise<never>(() => undefined)));
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "month"])} />);
    const button = screen.getByRole("button", { name: "Save guest access" });
    await userEvent.click(button);
    expect(button).toBeDisabled();
    await userEvent.click(rewind("Month"));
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
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "day"])} />);
    const button = screen.getByRole("button", { name: "Save guest access" });
    await userEvent.click(button);
    await userEvent.click(rewind("Day"));
    release();
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("turns the heatmap off", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["year"], true)} />);
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["year"], heatmap: false, showMore: false, rewind: storedRewind },
    ]);
  });

  it("keeps the stored show more when another choice is saved", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["year"], true, true)} />);
    await userEvent.click(detail("Activity heatmap"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["year"], heatmap: false, showMore: true, rewind: storedRewind },
    ]);
  });

  it("says guests see no statistics on the overview when none of its periods is chosen", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "year"])} />);
    const warning = "Guests see no statistics on the overview.";
    expect(screen.queryByText(warning)).toBeNull();
    await userEvent.click(overview("All time"));
    expect(within(group("Overview periods")).getByText(warning)).toBeInTheDocument();
    await userEvent.click(rewind("Year"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: [], heatmap: false, showMore: false, rewind: storedRewind },
    ]);
  });

  it("turns show more on and off", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["year"], true, true)} />);
    await userEvent.click(detail("Show more (top 25)"));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([
      { timeframes: ["year"], heatmap: true, showMore: false, rewind: storedRewind },
    ]);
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
  });
});
