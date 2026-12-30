import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { syncsKey } from "../../api/syncs";
import { conflict, problem, settings, syncRun, useSyncs } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { SyncCard } from "./SyncCard";

function renderCard() {
  return renderAt("/settings", <SyncCard settings={settings({ timezone: "UTC" })} pollMs={20} />);
}

async function runs() {
  return screen.findByRole("list", { name: "Latest syncs" });
}

describe("SyncCard: the latest runs", () => {
  it("lists a finished run with its counts and time in the configured zone", async () => {
    useSyncs(syncRun({ fetched: 1200, inserted: 1000, updated: 3, vanished: 2 }));
    renderCard();
    const run = within(await runs()).getByRole("listitem");
    expect(run).toHaveTextContent("Incremental");
    expect(run).toHaveTextContent("OK");
    expect(run).toHaveTextContent("1,200 fetched");
    expect(run).toHaveTextContent("1,000 new");
    expect(run).toHaveTextContent("3 updated");
    expect(run).toHaveTextContent("2 removed");
    expect(run).toHaveTextContent("Dec 12, 2026, 10:00");
  });

  it("explains a failed run's error class", async () => {
    useSyncs(syncRun({ status: "failed", error: "userNotFound" }));
    renderCard();
    expect(await runs()).toHaveTextContent(
      "Failed: ListenBrainz doesn't know the account's username.",
    );
  });

  // ADR-0017: LB sends an HTML page now and then, and asking again later is all there is to do.
  it("says what ListenBrainz sent when a sync failed as upstream", async () => {
    useSyncs(syncRun({ status: "failed", error: "upstream" }));
    renderCard();
    expect(await runs()).toHaveTextContent(
      "Failed: ListenBrainz sent something other than listens. Try again later.",
    );
  });

  // ADR-0017: the guard refuses the swap, so the count is of listens that are still here.
  it("says a refused swap would have removed listens, not that it did", async () => {
    useSyncs(syncRun({ mode: "full", status: "failed", error: "vanishedGuard", vanished: 5000 }));
    renderCard();
    const list = await runs();
    expect(list).toHaveTextContent("5,000 would have been removed");
    expect(list).not.toHaveTextContent("5,000 removed");
    expect(list).toHaveTextContent("so nothing changed");
  });

  it("explains a skipped run", async () => {
    useSyncs(syncRun({ status: "skipped", mode: "incremental" }));
    renderCard();
    expect(await runs()).toHaveTextContent("Skipped: another job was running.");
  });

  it("flags a reconciliation mismatch", async () => {
    useSyncs(
      syncRun({
        mode: "full",
        reconciliation: { lbCount: 1000, localCount: 900, mismatch: true, lbBehind: 0 },
      }),
    );
    renderCard();
    expect(await runs()).toHaveTextContent(
      "Fewer listens here (900) than ListenBrainz counts (1,000): check the account.",
    );
  });

  it("shows ListenBrainz's count lagging as information, not a mismatch", async () => {
    useSyncs(
      syncRun({
        mode: "full",
        reconciliation: { lbCount: 49950, localCount: 50240, mismatch: false, lbBehind: 290 },
      }),
    );
    renderCard();
    const list = await runs();
    expect(list).toHaveTextContent("ListenBrainz's count is 290 behind; it catches up on its own.");
    expect(list).not.toHaveTextContent("check the account");
  });

  it("says when there are no syncs yet", async () => {
    useSyncs();
    renderCard();
    expect(await screen.findByText("No syncs yet.")).toBeInTheDocument();
  });

  it("polls a running sync until it ends", async () => {
    let calls = 0;
    server.use(
      http.get("/api/syncs", () => {
        calls++;
        return HttpResponse.json({
          syncs: [
            calls < 3 ? syncRun({ status: "running", finishedAt: null, fetched: 50 }) : syncRun(),
          ],
        });
      }),
    );
    renderCard();
    expect(await runs()).toHaveTextContent("Running");
    expect(await screen.findByText("OK")).toBeInTheDocument();
  });
});

describe("SyncCard: the manual trigger", () => {
  it("starts an incremental sync", async () => {
    useSyncs();
    let body: unknown;
    server.use(
      http.post("/api/syncs", async ({ request }) => {
        body = await request.json();
        useSyncs(syncRun({ status: "running", finishedAt: null }));
        return HttpResponse.json(syncRun({ status: "running", finishedAt: null }), { status: 202 });
      }),
    );
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Sync new listens" }));
    expect(await runs()).toHaveTextContent("Running");
    expect(body).toEqual({ mode: "incremental" });
  });

  it("starts a full sync", async () => {
    useSyncs();
    let body: unknown;
    server.use(
      http.post("/api/syncs", async ({ request }) => {
        body = await request.json();
        const run = syncRun({ mode: "full", status: "running" });
        useSyncs(run);
        return HttpResponse.json(run, { status: 202 });
      }),
    );
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Full sync" }));
    await screen.findByText("Sync started.");
    expect(body).toEqual({ mode: "full" });
  });

  it.each([
    ["ok", syncRun({ id: 5, mode: "full" })],
    ["failed", syncRun({ id: 5, mode: "full", status: "failed", error: "unreachable" })],
  ])("stops saying the sync started once it has ended (%s)", async (_, ended) => {
    const running = syncRun({ id: 5, mode: "full", status: "running", finishedAt: null });
    useSyncs(syncRun({ id: 4 }));
    server.use(
      http.post("/api/syncs", () => {
        useSyncs(running, syncRun({ id: 4 }));
        return HttpResponse.json(running, { status: 202 });
      }),
    );
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Full sync" }));
    expect(await screen.findByText("Sync started.")).toBeInTheDocument();
    expect(await runs()).toHaveTextContent("Running");
    useSyncs(ended, syncRun({ id: 4 }));
    await waitFor(() => {
      expect(screen.queryByText("Running")).toBeNull();
    });
    expect(screen.queryByText("Sync started.")).toBeNull();
  });

  it("doesn't say it again when newer runs have pushed the ended one off the list", async () => {
    const running = syncRun({ id: 5, mode: "full", status: "running", finishedAt: null });
    useSyncs();
    server.use(
      http.post("/api/syncs", () => {
        useSyncs(running);
        return HttpResponse.json(running, { status: 202 });
      }),
    );
    const { client } = renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Full sync" }));
    expect(await screen.findByText("Sync started.")).toBeInTheDocument();
    useSyncs(...Array.from({ length: 10 }, (_, i) => syncRun({ id: 15 - i })));
    await act(() => client.refetchQueries({ queryKey: syncsKey }));
    await waitFor(() => {
      expect(screen.queryByText("Running")).toBeNull();
    });
    expect(screen.queryByText("Sync started.")).toBeNull();
  });

  it("says the sync started when the list can't be asked for again", async () => {
    useSyncs(syncRun({ id: 4 }));
    server.use(
      http.post("/api/syncs", () => {
        server.use(http.get("/api/syncs", () => problem(500)));
        return HttpResponse.json(syncRun({ id: 5, status: "running", finishedAt: null }), {
          status: 202,
        });
      }),
    );
    renderCard();
    await runs();
    await userEvent.click(screen.getByRole("button", { name: "Full sync" }));
    expect(await screen.findByText("Sync started.")).toBeInTheDocument();
  });

  it("says another job is running (409)", async () => {
    useSyncs();
    server.use(http.post("/api/syncs", () => conflict("job-running")));
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Sync new listens" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Another job is running (an import, a sync or a timezone change). Try again when it ends.",
    );
  });

  it("sends the admin to the setup when it isn't done (409)", async () => {
    useSyncs();
    server.use(http.post("/api/syncs", () => conflict("setup-required")));
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Sync new listens" }));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Cassetta has no ListenBrainz account yet.");
    expect(alert).not.toHaveTextContent("Another job");
    expect(within(alert).getByRole("link", { name: "Finish the setup" })).toHaveAttribute(
      "href",
      "/setup",
    );
  });

  it("doesn't take another conflict for a running job", async () => {
    useSyncs();
    server.use(http.post("/api/syncs", () => problem(409)));
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Sync new listens" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong.");
  });

  it("says when manual syncs may start again (429)", async () => {
    useSyncs();
    server.use(http.post("/api/syncs", () => problem(429, { "Retry-After": "540" })));
    renderCard();
    await userEvent.click(await screen.findByRole("button", { name: "Sync new listens" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many manual syncs. Try again in 9 minutes.",
    );
  });
});
