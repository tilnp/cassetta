import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../../api/client";
import {
  problem,
  restore,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { failRefetch, renderAt } from "../../test/render";
import { server } from "../../test/server";
import { restoreKey } from "../../api/backup";
import { RestoreStatus } from "./RestoreStatus";

const DATA = "/settings/data";
const section = () => screen.findByRole("region", { name: "Restore" });
const button = (region: HTMLElement) =>
  within(region).getByRole("button", { name: "Restore a backup…" });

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
    renderAt(DATA, <RestoreStatus pollMs={10} />, "admin");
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
    const { client } = renderAt(DATA, <RestoreStatus pollMs={60_000} />, "admin");
    await screen.findByRole("progressbar", { name: "Restore progress" });
    server.use(http.get("/api/restore", () => problem(503)));
    await failRefetch(client, restoreKey);
    expect(screen.getByRole("progressbar", { name: "Restore progress" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
