import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import {
  importJob,
  noRestore,
  problem,
  restore,
  settings,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { failRefetch, renderAt } from "../../test/render";
import { server } from "../../test/server";
import { restoreKey, useFollowRestore } from "../../api/backup";
import { SetupGate } from "../setup/SetupGate";
import { RestoreStatus } from "./RestoreStatus";

const DATA = "/settings/data";
const section = () => screen.findByRole("region", { name: "Restore" });
const button = (region: HTMLElement) =>
  within(region).getByRole("button", { name: "Restore a backup…" });

// Follow is what the app's layout does on every page.
function Follow() {
  useFollowRestore(10);
  return null;
}

describe("RestoreStatus", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings({ timezone: "UTC" });
    useSyncs();
  });

  it("is silent when there was no restore", async () => {
    useRestore();
    renderAt(DATA);
    const region = await section();
    await waitFor(() => {
      expect(within(region).queryByRole("status")).toBeNull();
    });
    expect(within(region).queryByRole("alert")).toBeNull();
    expect(button(region)).toBeEnabled();
  });

  it("shows how far a running restore is, also after a reload, and starts no other", async () => {
    useRestore(restore({ listens: 100 }));
    renderAt(DATA);
    const bar = await screen.findByRole("progressbar", { name: "Restore progress" });
    expect(bar).toHaveAttribute("aria-valuenow", "25");
    const region = await section();
    expect(region).toHaveTextContent("100 of 400 listens");
    expect(button(region)).toBeDisabled();
  });

  it("says what follows once every listen is in", async () => {
    useRestore(restore({ listens: 400 }));
    renderAt(DATA);
    const bar = await screen.findByRole("progressbar", { name: "Restore progress" });
    expect(bar).not.toHaveAttribute("aria-valuenow");
    expect(await section()).toHaveTextContent(/Checking everything/);
  });

  it("follows a restore to its end", async () => {
    let polls = 0;
    server.use(
      http.get("/api/restore", () => {
        polls++;
        return HttpResponse.json(
          polls < 3
            ? restore({ listens: polls * 100 })
            : restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" }),
        );
      }),
    );
    renderAt(
      DATA,
      <>
        <Follow />
        <RestoreStatus />
      </>,
      "admin",
    );
    expect(await screen.findByText(/400 listens restored/)).toHaveTextContent(
      "Dec 24, 2026, 10:01: 400 listens restored from the backup of Dec 20, 2026, 08:00.",
    );
    expect(screen.getByRole("link", { name: "See the overview" })).toHaveAttribute("href", "/");
    expect(polls).toBe(3);
  });

  it.each<[Schemas["RestoreError"], string]>([
    ["invalidBackup", "The backup is incomplete or damaged."],
    ["tooLarge", "The backup is over a size limit"],
    ["notEnoughSpace", "The disk has too little free space"],
    ["accountChanged", "The setup was finished meanwhile."],
    ["interrupted", "The server stopped while it ran."],
    ["internal", "the server log has the details"],
  ])("explains a failed restore: %s", async (error, text) => {
    useRestore(restore({ status: "failed", error, finishedAt: "2026-12-24T10:01:00Z" }));
    renderAt(DATA);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("The restore failed");
    expect(alert).toHaveTextContent(text);
    expect(alert).toHaveTextContent("Nothing was changed.");
    expect(button(await section())).toBeEnabled();
  });

  // The server knows a failed restore only until it stops: afterwards it answers with the one its database is from, or none.
  it.each([
    ["none", noRestore],
    [
      "an earlier one",
      restore({
        status: "ok",
        listens: 7,
        startedAt: "2026-12-01T10:00:00Z",
        finishedAt: "2026-12-01T10:01:00Z",
      }),
    ],
  ])("says that a server that stopped interrupted it, which then shows %s", async (_, after) => {
    useRestore(restore({ listens: 100 }));
    const { client } = renderAt(
      DATA,
      <>
        <Follow />
        <RestoreStatus />
      </>,
      "admin",
    );
    client.setQueryData(["stats", "totals"], { plays: 1 });
    await screen.findByRole("progressbar", { name: "Restore progress" });
    useRestore(after);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("The server stopped while it ran. Nothing was changed.");
    expect(client.getQueryData(["stats", "totals"])).toEqual({ plays: 1 });
    await act(() => client.refetchQueries({ queryKey: restoreKey }));
    expect(screen.getByRole("alert")).toHaveTextContent("The server stopped while it ran.");
  });

  it("says so when it can't be asked for, and asks again", async () => {
    server.use(http.get("/api/restore", () => problem(500)));
    renderAt(DATA);
    const region = await section();
    expect(await within(region).findByRole("alert")).toHaveTextContent("req-500");
    useRestore(restore({ listens: 100 }));
    await userEvent.click(within(region).getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("progressbar", { name: "Restore progress" })).toBeVisible();
  });

  it("keeps showing the progress when one poll fails", async () => {
    useRestore(restore({ listens: 100 }));
    const { client } = renderAt(DATA, <RestoreStatus />, "admin");
    await screen.findByRole("progressbar", { name: "Restore progress" });
    server.use(http.get("/api/restore", () => problem(503)));
    await failRefetch(client, restoreKey);
    expect(screen.getByRole("progressbar", { name: "Restore progress" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

// Everything the page knew was of the replaced database.
describe("after a restore", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings({ lbUsername: "before", timezone: "UTC" });
    useSyncs();
  });

  it("asks for everything again: statistics, settings and the setup's status", async () => {
    let done = false;
    useRestore(restore({ listens: 400 }));
    const asked: string[] = [];
    server.use(
      http.get("/api/setup", () => {
        asked.push("setup");
        return HttpResponse.json({ complete: true });
      }),
      http.get("/api/settings", () => {
        asked.push("settings");
        return HttpResponse.json(
          settings({
            lbUsername: done ? "after" : "before",
            timezone: done ? "Asia/Kolkata" : "UTC",
          }),
        );
      }),
      http.get("/api/restore", () =>
        HttpResponse.json(
          done
            ? restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" })
            : restore({ listens: 400 }),
        ),
      ),
    );
    const { client } = renderAt(
      DATA,
      <SetupGate>
        <Follow />
        <RestoreStatus />
      </SetupGate>,
      "admin",
    );
    client.setQueryData(["stats", "totals"], { plays: 1 });
    await screen.findByRole("progressbar", { name: "Restore progress" });
    asked.length = 0;
    done = true;
    // The time is in the restored timezone.
    expect(await screen.findByText(/400 listens restored/)).toHaveTextContent("15:31");
    await waitFor(() => {
      expect(new Set(asked)).toEqual(new Set(["settings", "setup"]));
    });
    expect(client.getQueryData(["stats", "totals"])).toBeUndefined();
    expect(client.getQueryData(["session"])).toEqual({ role: "admin" });
  });

  it("does so on every page, not only where the restore was started", async () => {
    useSession("admin");
    useRestore(restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" }));
    const { client } = renderAt("/settings/info");
    await screen.findByRole("heading", { name: "Info" });
    client.setQueryData(["stats", "totals"], { plays: 1 });
    act(() => {
      client.setQueryData(restoreKey, restore({ listens: 100 }));
    });
    await waitFor(
      () => {
        expect(client.getQueryData(["stats", "totals"])).toBeUndefined();
      },
      { timeout: 3000 },
    );
  });

  const later = { startedAt: "2026-12-24T11:00:00Z" };
  it.each([
    ["one that ended before the page saw it run", noRestore, restore({ status: "ok" })],
    ["a later one", restore({ status: "ok" }), restore({ status: "ok", ...later })],
    [
      "one that a later one hides, which failed",
      restore(),
      restore({ status: "failed", error: "invalidBackup", ...later }),
    ],
  ])("does so after %s", async (_, before, after) => {
    useSession("admin");
    useRestore(after);
    const { client } = renderAt(DATA, <Follow />, "admin");
    await act(async () => {
      client.setQueryData(restoreKey, before);
      client.setQueryData(["stats", "totals"], { plays: 1 });
      await delay(5); // the page hears of it in a later task
    });
    act(() => {
      client.setQueryData(restoreKey, after);
    });
    await waitFor(() => {
      expect(client.getQueryData(["stats", "totals"])).toBeUndefined();
    });
  });

  it("asks for nothing again when the page opens after it", async () => {
    useRestore(restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" }));
    const { client } = renderAt(
      DATA,
      <>
        <Follow />
        <RestoreStatus />
      </>,
      "admin",
    );
    client.setQueryData(["stats", "totals"], { plays: 1 });
    await screen.findByText(/400 listens restored/);
    expect(client.getQueryData(["stats", "totals"])).toEqual({ plays: 1 });
  });

  it("forgets the import that the address names, which the restore removed", async () => {
    server.use(
      http.get("/api/imports/7", () => HttpResponse.json(importJob({ status: "ok" }))),
      http.post("/api/restore", () => {
        useRestore(restore());
        return HttpResponse.json(restore(), { status: 202 });
      }),
    );
    useRestore();
    renderAt("/settings/data?job=7");
    await screen.findByRole("region", { name: "Import finished" });
    await userEvent.click(await screen.findByRole("button", { name: "Restore a backup…" }));
    const dialog = screen.getByRole("dialog", { name: "Restore a backup" });
    await userEvent.upload(
      within(dialog).getByLabelText("Backup (.zip)"),
      new File(["PK"], "b.zip", { type: "application/zip" }),
    );
    await userEvent.type(within(dialog).getByLabelText(/Type “replace”/), "replace");
    await userEvent.click(within(dialog).getByRole("button", { name: "Replace everything" }));
    await screen.findByRole("progressbar", { name: "Restore progress" });
    await waitFor(() => {
      expect(screen.queryByRole("region", { name: "Import finished" })).toBeNull();
    });
  });
});
