import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { GuestAccessCard } from "./GuestAccessCard";

// The owner's order (PR #11 review): coarse to fine, then the rolling ones, then custom.
const KINDS = [
  "All time",
  "Any year",
  "Any month",
  "Any week",
  "Any day",
  "Last 7 days",
  "Last 30 days",
  "Last 365 days",
  "Custom range",
];

const access = (timeframes: string[], heatmap = false, showMore = false) =>
  settings({ guestAccess: { timeframes: timeframes as never, heatmap, showMore } });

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
  it("has one checkbox per timeframe kind in order, then the heatmap, the stored ones checked", () => {
    renderAt("/settings", <GuestAccessCard settings={access(["year", "all-time"], true)} />);
    const labels = (group: HTMLElement) =>
      Array.from(group.querySelectorAll("input[type=checkbox]")).map(
        (b) => (b as HTMLInputElement).labels?.[0]?.textContent,
      );
    const periods = screen.getByRole("group", { name: "Periods" });
    expect(periods).toHaveAccessibleDescription("Shared by the overview and Rewind.");
    expect(labels(periods)).toEqual(KINDS);
    const details = screen.getByRole("group", { name: "Revealing details" });
    expect(details).toHaveAccessibleDescription("Each is off until you turn it on.");
    expect(labels(details)).toEqual(["Activity heatmap"]);
    expect(screen.getByRole("checkbox", { name: "Any year" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "All time" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Any month" })).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toBeChecked();
  });

  it("hints that day, week and the last 7 days reveal daily habits, and what custom and the heatmap mean", () => {
    renderAt("/settings", <GuestAccessCard settings={access([])} />);
    for (const name of ["Any week", "Any day", "Last 7 days"])
      expect(screen.getByRole("checkbox", { name })).toHaveAccessibleDescription(
        "Reveals daily listening habits.",
      );
    for (const name of ["All time", "Any year", "Any month", "Last 30 days", "Last 365 days"])
      expect(screen.getByRole("checkbox", { name })).not.toHaveAccessibleDescription();
    expect(screen.getByRole("checkbox", { name: "Custom range" })).toHaveAccessibleDescription(
      "A guest's range covers whole calendar months.",
    );
    expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toHaveAccessibleDescription(
      "Shows plays per day, so it reveals daily listening habits.",
    );
  });

  it("saves the kinds in the API's order with the heatmap, in one request", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time"])} />);
    await userEvent.click(screen.getByRole("checkbox", { name: "Last 7 days" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Any week" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Activity heatmap" }));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    expect(await screen.findByText("Guest access saved.")).toBeInTheDocument();
    expect(sent).toEqual([
      { timeframes: ["last-7-days", "week", "all-time"], heatmap: true, showMore: false },
    ]);
  });

  it("stops saying saved once a choice changes again", async () => {
    captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "month"])} />);
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(screen.getByRole("checkbox", { name: "Any month" }));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(screen.getByRole("checkbox", { name: "Activity heatmap" }));
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("keeps Save disabled while a save is on its way, even if a choice changes", async () => {
    server.use(http.put("/api/settings/guest-access", () => new Promise<never>(() => undefined)));
    renderAt("/settings", <GuestAccessCard settings={access(["all-time", "month"])} />);
    const button = screen.getByRole("button", { name: "Save guest access" });
    await userEvent.click(button);
    expect(button).toBeDisabled();
    await userEvent.click(screen.getByRole("checkbox", { name: "Any month" }));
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
    await userEvent.click(screen.getByRole("checkbox", { name: "Any day" }));
    release();
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    expect(screen.queryByText("Guest access saved.")).toBeNull();
  });

  it("turns the heatmap off", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["year"], true)} />);
    await userEvent.click(screen.getByRole("checkbox", { name: "Activity heatmap" }));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([{ timeframes: ["year"], heatmap: false, showMore: false }]);
  });

  it("keeps the stored show more when it saves", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["year"], true, true)} />);
    await userEvent.click(screen.getByRole("checkbox", { name: "Activity heatmap" }));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([{ timeframes: ["year"], heatmap: false, showMore: true }]);
  });

  it("says guests see no statistics when no timeframe is chosen", async () => {
    const sent = captureSave();
    renderAt("/settings", <GuestAccessCard settings={access(["all-time"])} />);
    expect(screen.queryByText("Guests see no statistics.")).toBeNull();
    await userEvent.click(screen.getByRole("checkbox", { name: "All time" }));
    expect(screen.getByText("Guests see no statistics.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    expect(sent).toEqual([{ timeframes: [], heatmap: false, showMore: false }]);
  });

  it("shows the admin a failure with its request id", async () => {
    server.use(http.put("/api/settings/guest-access", () => problem(500)));
    renderAt("/settings", <GuestAccessCard settings={settings()} />, "admin");
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings", <GuestAccessCard />);
    expect(screen.getByRole("checkbox", { name: "All time" })).toBeDisabled();
    expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Save guest access" })).toBeDisabled();
  });
});
