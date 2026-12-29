import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { setupKey } from "../../api/setup";
import {
  conflict,
  problem,
  restore,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
  useTotals,
} from "../../test/handlers";
import { failRefetch, renderAt } from "../../test/render";
import { server } from "../../test/server";

async function submit(name: string) {
  await userEvent.type(await screen.findByLabelText("ListenBrainz username"), name);
  await userEvent.click(screen.getByRole("button", { name: "Save and continue" }));
}

describe("first-run setup", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(false);
    useTotals();
    useRestore();
  });

  it("sends the admin to setup until it is done", async () => {
    renderAt("/");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Set up Cassetta" }),
    ).toBeInTheDocument();
  });

  // Signing out lives only in Settings › Account (docs/design.md), so Settings stays open before setup is done: an
  // admin on a shared computer can always sign out (code review of PR #11).
  it("lets the admin reach Settings to sign out before setup is done", async () => {
    useSettings({ lbUsername: null });
    useSyncs();
    let signedOut = false;
    server.use(
      http.delete("/api/session", () => {
        signedOut = true;
        useSession("guest");
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderAt("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeInTheDocument();
    expect(signedOut).toBe(true);
  });

  // The status is asked for every minute until the setup is done; one that fails must not disturb whoever types.
  it("keeps the page as it is when asking for the status again fails", async () => {
    const { client } = renderAt("/setup");
    const username = await screen.findByLabelText("ListenBrainz username");
    await userEvent.type(username, "rob");
    server.use(http.get("/api/setup", () => problem(503)));
    await failRefetch(client, setupKey);
    expect(username).toHaveValue("rob");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says when the status can't be read at all", async () => {
    server.use(http.get("/api/setup", () => problem(503)));
    renderAt("/setup");
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.getByLabelText("ListenBrainz username")).toBeInTheDocument();
  });

  it("saves the username and shows the empty overview", async () => {
    let body: unknown;
    server.use(
      http.post("/api/setup", async ({ request }) => {
        body = await request.json();
        useSetup(true);
        return HttpResponse.json({ lbUsername: "listener" }, { status: 201 });
      }),
    );
    renderAt("/setup");
    await submit("listener");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(body).toEqual({ lbUsername: "listener" });
  });

  it("shows the field error of a 400", async () => {
    server.use(
      http.post("/api/setup", () =>
        problem(400, {}, { errors: [{ path: "/lbUsername", rule: "invalid" }] }),
      ),
    );
    renderAt("/setup");
    await submit(" spaced ");
    await screen.findByText(/Not a ListenBrainz username/);
    const field = screen.getByLabelText("ListenBrainz username");
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveAccessibleDescription(
      /Not a ListenBrainz username: no spaces at either end, no control characters\./,
    );
  });

  it("goes home when setup was done meanwhile (409)", async () => {
    server.use(
      http.post("/api/setup", () => {
        useSetup(true);
        return problem(409);
      }),
    );
    renderAt("/setup");
    await submit("listener");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  it("sends the admin home from setup once it is done", async () => {
    useSetup(true);
    renderAt("/setup");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  // ADR-0019: there is nothing to lose yet, so no word is typed.
  describe("restoring a backup instead", () => {
    async function upload() {
      const region = await screen.findByRole("region", { name: "Restore a backup" });
      expect(within(region).queryByLabelText(/Type “replace”/)).toBeNull();
      expect(within(region).getByRole("button", { name: "Restore" })).toBeDisabled();
      await userEvent.upload(
        within(region).getByLabelText("Backup (.zip)"),
        new File(["PK"], "b.zip", { type: "application/zip" }),
      );
      await userEvent.click(within(region).getByRole("button", { name: "Restore" }));
      return region;
    }

    // Signing in drops what the page knew as a guest: the restore is followed all the same.
    it.each([
      ["", "/setup"],
      [" after a sign-in without a page load", "/login"],
    ])("follows the restore%s, then shows the overview", async (_, path) => {
      let asked = "none";
      if (path === "/login") useSession("guest");
      server.use(
        http.post("/api/session", () => {
          useSession("admin");
          return HttpResponse.json({ role: "admin" });
        }),
      );
      server.use(
        http.post("/api/restore", ({ request }) => {
          asked = new URL(request.url).search;
          return HttpResponse.json(restore({ listens: 100 }), { status: 202 });
        }),
      );
      renderAt(path);
      if (path === "/login") {
        await userEvent.type(await screen.findByLabelText("Password"), "the password of the admin");
        await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
      }
      await upload();
      expect(
        await screen.findByRole("progressbar", { name: "Restore progress" }),
      ).toBeInTheDocument();
      expect(document.activeElement).not.toBe(document.body); // the button that had the focus is gone
      expect(document.activeElement).toContainElement(
        screen.getByRole("progressbar", { name: "Restore progress" }),
      );
      expect(asked).toBe("");
      expect(screen.queryByRole("button", { name: "Restore" })).toBeNull(); // one at a time
      expect(screen.queryByRole("button", { name: "Save and continue" })).toBeNull();
      useSetup(true);
      useSettings();
      useRestore(restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" }));
      expect(
        await screen.findByRole("heading", { level: 1, name: "Overview" }, { timeout: 3000 }),
      ).toBeInTheDocument();
    });

    it("shows the overview after one that ended before its lost answer was made up for", async () => {
      server.use(
        http.post("/api/restore", () => {
          useSetup(true);
          useSettings();
          useRestore(restore({ status: "ok", listens: 400, finishedAt: "2026-12-24T10:01:00Z" }));
          return HttpResponse.error();
        }),
      );
      renderAt("/setup");
      await upload();
      expect(
        await screen.findByRole("heading", { level: 1, name: "Overview" }, { timeout: 3000 }),
      ).toBeInTheDocument();
    });

    it("says why it was refused, and why it failed", async () => {
      server.use(
        http.post("/api/restore", () =>
          problem(400, {}, { errors: [{ path: "", rule: "backup" }] }),
        ),
      );
      renderAt("/setup");
      const region = await upload();
      expect(await within(region).findByRole("alert")).toHaveTextContent(
        "This zip isn't a backup of Cassetta, or it is damaged.",
      );
      useRestore(restore({ status: "failed", error: "invalidBackup" }));
      server.use(http.post("/api/restore", () => HttpResponse.json(restore(), { status: 202 })));
      await userEvent.click(within(region).getByRole("button", { name: "Restore" }));
      expect(await screen.findByText("The restore failed", {}, { timeout: 3000 })).toBeVisible();
      expect(screen.getByRole("button", { name: "Save and continue" })).toBeEnabled();
    });

    it.each([
      ["before", problem(400, {}, { errors: [{ path: "confirmReplace", rule: "required" }] })],
      ["during", conflict("account-changed")],
    ])("sends to Settings when the setup was finished %s the upload", async (_, answer) => {
      server.use(http.post("/api/restore", () => answer));
      renderAt("/setup");
      const region = await upload();
      expect(await within(region).findByRole("alert")).toHaveTextContent(
        "Cassetta has an account now.",
      );
    });

    it("is the admin's: a guest gets the sign-in", async () => {
      useSession("guest");
      renderAt("/setup");
      expect(await screen.findByLabelText("Password")).toBeInTheDocument();
      expect(screen.queryByRole("region", { name: "Restore a backup" })).toBeNull();
    });
  });
});
