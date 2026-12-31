import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { problem, settings, useSettings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { renderStored } from "../../test/storedSettings";
import { unsavedNow } from "../../unsaved/state";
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
    expect(await screen.findByText("Timezone set to America/New_York.")).toBeInTheDocument();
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

  // Another tab or device: the zone it set shows, and a save here doesn't undo it (#155).
  describe("as the zone changes elsewhere", () => {
    type Rebuild = Schemas["TimezoneRebuild"];
    const zone = () => screen.getByRole("combobox", { name: "Timezone" });
    const change = () => screen.getByRole("button", { name: "Change timezone" });
    const start = "Europe/Ljubljana";

    // show renders the card; a change is accepted and runs until the test stores its end.
    function show() {
      const sent: string[] = [];
      const page = renderStored((s) => <TimezoneCard settings={s} pollMs={20} />, {
        timezone: start,
      });
      server.use(
        http.put("/api/settings/timezone", async ({ request }) => {
          const { timezone } = (await request.json()) as { timezone: string };
          sent.push(timezone);
          const timezoneRebuild: Rebuild = { state: "running", zone: timezone };
          page.store({ timezoneRebuild });
          return HttpResponse.json(timezoneRebuild, { status: 202 });
        }),
      );
      return { ...page, sent };
    }

    it("follows the stored zone, also one the browser doesn't list", async () => {
      const { elsewhere, sent } = show();
      await elsewhere({ timezone: "Etc/GMT+5" });
      await waitFor(() => {
        expect(zone()).toHaveValue("Etc/GMT+5");
      });
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Etc/GMT+5…");
      expect(sent).toEqual(["Etc/GMT+5"]);
    });

    it("keeps a choice until it is the stored zone", async () => {
      const { store, elsewhere } = show();
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      await elsewhere({ timezone: "UTC" });
      expect(zone()).toHaveValue("Asia/Tokyo");
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      expect(zone()).toHaveValue("Asia/Tokyo"); // the stored one is still UTC
      store({ timezone: "Asia/Tokyo", timezoneRebuild: { state: "ok", zone: "Asia/Tokyo" } });
      await screen.findByText("Timezone set to Asia/Tokyo.");
      expect(zone()).toHaveValue("Asia/Tokyo");
      // Stored, it is a choice no more: the next change elsewhere shows too.
      await elsewhere({ timezone: "America/New_York" });
      await waitFor(() => {
        expect(zone()).toHaveValue("America/New_York");
      });
    });

    it("keeps the choice after a rebuild that failed", async () => {
      const { store, elsewhere } = show();
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      store({ timezoneRebuild: { state: "failed", zone: "Asia/Tokyo" } });
      await screen.findByText("The change to Asia/Tokyo failed; the old zone stays.");
      expect(zone()).toHaveValue("Asia/Tokyo");
      // Nor does another tab's change end it.
      await elsewhere({ timezone: "UTC", timezoneRebuild: { state: "running", zone: "UTC" } });
      await screen.findByText("Rebuilding local times for UTC…");
      store({ timezoneRebuild: { state: "ok", zone: "UTC" } });
      await screen.findByText("Timezone set to UTC.");
      expect(zone()).toHaveValue("Asia/Tokyo");
    });

    // A hidden tab doesn't poll: it may see nothing of its own change's end, only what another tab did after it.
    it.each([
      ["is done", { timezone: "UTC", timezoneRebuild: { state: "ok", zone: "UTC" } }],
      ["runs", { timezone: "Asia/Tokyo", timezoneRebuild: { state: "running", zone: "UTC" } }],
    ] as const)(
      "follows the stored zone when the next change elsewhere %s before this one was seen to end",
      async (_, seen) => {
        const { store } = show();
        await userEvent.selectOptions(zone(), "Asia/Tokyo");
        await userEvent.click(change());
        await screen.findByText("Rebuilding local times for Asia/Tokyo…");
        store(seen);
        await screen.findByText(/UTC[.…]$/);
        store({ timezone: "UTC", timezoneRebuild: { state: "ok", zone: "UTC" } });
        await screen.findByText("Timezone set to UTC.");
        await waitFor(() => {
          expect(zone()).toHaveValue("UTC");
        });
      },
    );

    // Leaving the page loses nothing that the server is working on (ADR-0005).
    it("has nothing unsaved while its change is worked on, but again if that fails", async () => {
      const { store, elsewhere } = show();
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      expect(unsavedNow()).toBe("changed");
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      expect(unsavedNow()).toBe("nothing");
      await userEvent.selectOptions(zone(), "UTC");
      expect(unsavedNow()).toBe("changed");
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      expect(unsavedNow()).toBe("nothing");
      store({ timezoneRebuild: { state: "failed", zone: "Asia/Tokyo" } });
      await screen.findByText("The change to Asia/Tokyo failed; the old zone stays.");
      expect(unsavedNow()).toBe("changed");
      // Another device's change is no save of this one.
      await elsewhere({ timezoneRebuild: { state: "running", zone: "UTC" } });
      await screen.findByText("Rebuilding local times for UTC…");
      expect(unsavedNow()).toBe("changed");
      await userEvent.selectOptions(zone(), "UTC");
      expect(unsavedNow()).toBe("nothing");
    });

    it("has nothing unsaved once its change is done", async () => {
      const { store } = show();
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      store({ timezone: "Asia/Tokyo", timezoneRebuild: { state: "ok", zone: "Asia/Tokyo" } });
      await screen.findByText("Timezone set to Asia/Tokyo.");
      expect(unsavedNow()).toBe("nothing");
    });

    it("keeps a zone chosen while the rebuild runs", async () => {
      const { store } = show();
      await userEvent.selectOptions(zone(), "Asia/Tokyo");
      await userEvent.click(change());
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      await userEvent.selectOptions(zone(), start); // the stored one, until the rebuild is done
      store({ timezone: "Asia/Tokyo", timezoneRebuild: { state: "ok", zone: "Asia/Tokyo" } });
      await screen.findByText("Timezone set to Asia/Tokyo.");
      expect(zone()).toHaveValue(start);
    });
  });
});
