import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { problem, settings, useSettings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { TimezoneCard } from "./TimezoneCard";

function renderCard(s: Schemas["Settings"] = settings()) {
  return renderAt("/settings", <TimezoneCard settings={s} pollMs={20} />);
}

describe("TimezoneCard", () => {
  it("shows the stored zone", () => {
    useSettings();
    renderCard();
    expect(screen.getByRole("combobox", { name: "Timezone" })).toHaveValue("Europe/Ljubljana");
  });

  it("changes the zone and follows the rebuild until it is done", async () => {
    useSettings();
    let body: unknown;
    let polls = 0;
    server.use(
      http.put("/api/settings/timezone", async ({ request }) => {
        body = await request.json();
        server.use(
          http.get("/api/settings", () => {
            polls++;
            return HttpResponse.json(
              settings({
                timezone: polls < 3 ? "Europe/Ljubljana" : "America/New_York",
                timezoneRebuild: { state: polls < 3 ? "running" : "ok", zone: "America/New_York" },
              }),
            );
          }),
        );
        return HttpResponse.json({ state: "running", zone: "America/New_York" }, { status: 202 });
      }),
    );
    renderCard();
    await userEvent.selectOptions(
      screen.getByRole("combobox", { name: "Timezone" }),
      "America/New_York",
    );
    await userEvent.click(screen.getByRole("button", { name: "Change timezone" }));
    expect(
      await screen.findByText("Rebuilding local times for America/New_York…"),
    ).toBeInTheDocument();
    expect(await screen.findByText("Timezone changed to America/New_York.")).toBeInTheDocument();
    expect(body).toEqual({ timezone: "America/New_York" });
  });

  it("says when the last change failed", () => {
    useSettings();
    renderCard(settings({ timezoneRebuild: { state: "failed", zone: "Asia/Tokyo" } }));
    expect(
      screen.getByText("The change to Asia/Tokyo failed; the old zone stays."),
    ).toBeInTheDocument();
  });

  it("says another job is running (409)", async () => {
    useSettings();
    server.use(http.put("/api/settings/timezone", () => problem(409)));
    renderCard();
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Timezone" }), "UTC");
    await userEvent.click(screen.getByRole("button", { name: "Change timezone" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Another job is running (an import, a sync or a timezone change). Try again when it ends.",
    );
  });

  it("shows the field error of an unknown zone (400 ianaZone)", async () => {
    useSettings();
    server.use(
      http.put("/api/settings/timezone", () =>
        problem(400, {}, { errors: [{ path: "/timezone", rule: "ianaZone" }] }),
      ),
    );
    renderCard();
    await userEvent.click(screen.getByRole("button", { name: "Change timezone" }));
    await screen.findByText("Cassetta doesn't know this zone.");
    expect(screen.getByRole("combobox", { name: "Timezone" })).toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("keeps a stored zone the browser doesn't list", () => {
    useSettings();
    renderCard(settings({ timezone: "Etc/GMT+5" }));
    expect(screen.getByRole("combobox", { name: "Timezone" })).toHaveValue("Etc/GMT+5");
  });
});
