import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { GuestTimeframesCard } from "./GuestTimeframesCard";

const LABELS = [
  "Last 7 days",
  "Last 30 days",
  "Last 365 days",
  "Any day",
  "Any week",
  "Any month",
  "Any year",
  "Custom range",
  "All time",
];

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

describe("GuestTimeframesCard", () => {
  it("lists every kind in order, the stored ones checked", () => {
    renderAt(
      "/settings",
      <GuestTimeframesCard
        settings={settings({ guestAccess: { timeframes: ["year", "all-time"], heatmap: false } })}
      />,
    );
    const boxes = screen.getAllByRole("checkbox");
    expect(boxes.map((b) => (b as HTMLInputElement).labels?.[0]?.textContent)).toEqual(LABELS);
    expect(screen.getByRole("checkbox", { name: "Any year" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "All time" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Any month" })).not.toBeChecked();
  });

  it("saves the kinds in the API's order", async () => {
    const sent = captureSave();
    renderAt(
      "/settings",
      <GuestTimeframesCard
        settings={settings({ guestAccess: { timeframes: ["all-time"], heatmap: true } })}
      />,
    );
    await userEvent.click(screen.getByRole("checkbox", { name: "Last 7 days" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Any week" }));
    await userEvent.click(screen.getByRole("button", { name: "Save guest timeframes" }));
    expect(await screen.findByText("Guest timeframes saved.")).toBeInTheDocument();
    expect(sent).toEqual([{ timeframes: ["last-7-days", "week", "all-time"], heatmap: true }]);
  });

  it("says guests see no statistics when none is chosen", async () => {
    const sent = captureSave();
    renderAt(
      "/settings",
      <GuestTimeframesCard
        settings={settings({ guestAccess: { timeframes: ["all-time"], heatmap: true } })}
      />,
    );
    expect(screen.queryByText("Guests see no statistics.")).toBeNull();
    await userEvent.click(screen.getByRole("checkbox", { name: "All time" }));
    expect(screen.getByText("Guests see no statistics.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save guest timeframes" }));
    await screen.findByText("Guest timeframes saved.");
    expect(sent).toEqual([{ timeframes: [], heatmap: true }]);
  });

  it("shows a failure with its request id", async () => {
    server.use(http.put("/api/settings/guest-access", () => problem(500)));
    renderAt("/settings", <GuestTimeframesCard settings={settings()} />, "admin");
    await userEvent.click(screen.getByRole("button", { name: "Save guest timeframes" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings", <GuestTimeframesCard />);
    expect(screen.getByRole("checkbox", { name: "All time" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Save guest timeframes" })).toBeDisabled();
  });
});
