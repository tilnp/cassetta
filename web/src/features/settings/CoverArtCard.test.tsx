import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import { settingsKey } from "../../api/settings";
import { problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { renderStored } from "../../test/storedSettings";
import { CoverArtCard } from "./CoverArtCard";

const box = () => screen.getByRole("checkbox", { name: "Show covers" });
const save = () => screen.getByRole("button", { name: "Save cover art" });

// saves answers the save with what it was sent, and records it.
function saves() {
  const sent: unknown[] = [];
  server.use(
    http.put("/api/settings/cover-art", async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      sent.push(body);
      return HttpResponse.json(body);
    }),
  );
  return sent;
}

describe("CoverArtCard", () => {
  it("shows the stored choice, and says what is sent to whom", () => {
    renderAt("/settings", <CoverArtCard settings={settings({ coverArt: { enabled: false } })} />);
    expect(box()).not.toBeChecked();
    const card = screen.getByRole("region", { name: "Cover art" });
    expect(card).toHaveTextContent(/Cover Art Archive/);
    expect(card).toHaveTextContent(/MusicBrainz release/);
    expect(card).toHaveTextContent(/browsers never contact the archive/);
  });

  it("switches covers off, and the charts are asked for again", async () => {
    const sent = saves();
    const { client } = renderAt("/settings", <CoverArtCard settings={settings()} />);
    client.setQueryData(settingsKey, settings());
    const chart = ["stats", "artists", { timeframe: "all-time" }, 5, 0];
    client.setQueryData(chart, { total: 0, rows: [] });
    await userEvent.click(box());
    await userEvent.click(save());
    expect(await screen.findByText("Cover art saved.")).toBeInTheDocument();
    expect(sent).toEqual([{ enabled: false }]);
    expect(client.getQueryData(settingsKey)).toEqual(settings({ coverArt: { enabled: false } }));
    expect(client.getQueryState(chart)?.isInvalidated).toBe(true);
    await userEvent.click(box());
    expect(screen.queryByText("Cover art saved.")).toBeNull();
  });

  it("can't be saved twice at once", async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    server.use(
      http.put("/api/settings/cover-art", async () => {
        await held;
        return HttpResponse.json({ enabled: true });
      }),
    );
    renderAt("/settings", <CoverArtCard settings={settings()} />);
    await userEvent.click(save());
    expect(save()).toBeDisabled();
    release();
    await waitFor(() => {
      expect(save()).toBeEnabled();
    });
  });

  it("shows a failure with its request id", async () => {
    server.use(http.put("/api/settings/cover-art", () => problem(500)));
    renderAt("/settings", <CoverArtCard settings={settings()} />, "admin");
    await userEvent.click(save());
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    expect(screen.queryByText("Cover art saved.")).toBeNull();
  });

  // Another tab or device: what it stored shows, and a save here doesn't undo it (#155).
  it("follows what is stored, and keeps a choice that isn't saved yet", async () => {
    const sent: Schemas["CoverArt"][] = [];
    const { store, elsewhere } = renderStored((s) => <CoverArtCard settings={s} />, {
      coverArt: { enabled: true },
    });
    server.use(
      http.put("/api/settings/cover-art", async ({ request }) => {
        const coverArt = (await request.json()) as Schemas["CoverArt"];
        sent.push(coverArt);
        store({ coverArt });
        return HttpResponse.json(coverArt);
      }),
    );
    const covers = screen.getByRole("checkbox", { name: "Show covers" });
    await elsewhere({ coverArt: { enabled: false } });
    await waitFor(() => {
      expect(covers).not.toBeChecked();
    });
    await userEvent.click(covers);
    await elsewhere({ timezone: "UTC" }); // read again, with covers still off
    expect(covers).toBeChecked();
    await userEvent.click(screen.getByRole("button", { name: "Save cover art" }));
    await screen.findByText("Cover art saved.");
    expect(sent).toEqual([{ enabled: true }]);
    // Saved, it is a choice no more: the next change elsewhere shows too.
    await elsewhere({ coverArt: { enabled: false } });
    await waitFor(() => {
      expect(covers).not.toBeChecked();
    });
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings", <CoverArtCard />);
    expect(box()).toBeDisabled();
    expect(save()).toBeDisabled();
  });
});
