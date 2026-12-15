import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router";

import { AppRoutes } from "../../AppRoutes";
import { problem, useSession, useSettings, useSetup, useSyncs } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { SCHEME_KEY } from "../../theme";

// docs/design.md (Settings): the admin's sections are pages of their own, the index on the left linking them.
const pages = [
  ["appearance", "Appearance", ["Appearance"]],
  ["timezone", "Timezone", ["Timezone"]],
  ["guest-access", "Guest access", ["Guest access"]],
  ["sync", "Sync", ["Sync with ListenBrainz"]],
  ["schedule", "Schedule", ["Sync schedule"]],
  ["data", "Data", ["Data"]],
  ["account", "Account", ["ListenBrainz account", "Account"]],
] as const;

const allRegions = pages.flatMap(([, , regions]) => regions);
const adminRegions = allRegions.filter((name) => name !== "Appearance");

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="address">{pathname + search + hash}</output>;
}

function renderWithAddress(path: string) {
  return renderAt(
    path,
    <>
      <AppRoutes />
      <Where />
    </>,
  );
}

const address = () => screen.getByRole("status", { name: "address" });

// A page's sections render first as their skeleton, then loaded: wait for the loaded ones.
async function loaded(region: string) {
  await waitFor(() => {
    expect(screen.getByRole("region", { name: region })).toBeInTheDocument();
    expect(screen.queryByText("Loading the settings")).toBeNull();
  });
}

afterEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute("data-scheme");
});

describe("SettingsPage for the admin", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    useSettings();
  });

  it("opens the first section at /settings", async () => {
    renderWithAddress("/settings");
    await waitFor(() => {
      expect(address().textContent).toBe("/settings/appearance");
    });
    expect(screen.getByRole("region", { name: "Appearance" })).toBeInTheDocument();
  });

  it.each(pages)("shows /settings/%s alone (%s)", async (id, label, regions) => {
    renderAt(`/settings/${id}`);
    for (const name of regions) expect(await screen.findByRole("region", { name })).toBeVisible();
    await loaded(regions[0]);
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    for (const name of allRegions.filter((n) => !(regions as readonly string[]).includes(n)))
      expect(screen.queryByRole("region", { name }), name).toBeNull();
    expect(document.title).toBe(`${label} · Settings · Cassetta`);
  });

  it("indexes the pages, marking the current one", async () => {
    renderAt("/settings/sync");
    const index = await screen.findByRole("navigation", { name: "Settings sections" });
    const links = within(index).getAllByRole("link");
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual(
      pages.map(([id, label]) => [label, `/settings/${id}`]),
    );
    expect(within(index).getByRole("link", { name: "Sync" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(within(index).getAllByRole("link", { current: "page" })).toHaveLength(1);
  });

  it("goes to a page from the index", async () => {
    renderWithAddress("/settings/appearance");
    const index = await screen.findByRole("navigation", { name: "Settings sections" });
    await userEvent.click(within(index).getByRole("link", { name: "Schedule" }));
    expect(await screen.findByRole("form", { name: "Sync schedule" })).toBeInTheDocument();
    expect(address()).toHaveTextContent(/^\/settings\/schedule$/);
    expect(screen.queryByRole("region", { name: "Appearance" })).toBeNull();
  });

  it("says an unknown section is not found", async () => {
    renderAt("/settings/nope");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Page not found" }),
    ).toBeInTheDocument();
  });

  // docs/design.md (Settings): old links land on their page, an import's job kept.
  it.each([
    ["/settings#appearance", "/settings/appearance"],
    ["/settings#listenbrainz", "/settings/account"],
    ["/settings#timezone", "/settings/timezone"],
    ["/settings#guest-access", "/settings/guest-access"],
    ["/settings#sync", "/settings/sync"],
    ["/settings#data", "/settings/data"],
    ["/settings#account", "/settings/account"],
    ["/settings?job=42#data", "/settings/data?job=42"],
    ["/settings#nothing", "/settings/appearance"],
  ])("sends the old link %s to %s", async (from, to) => {
    server.use(http.get("/api/imports/42", () => problem(404)));
    renderWithAddress(from);
    await waitFor(() => {
      expect(address().textContent).toBe(to);
    });
  });

  it("shows the ListenBrainz username on Account, read-only", async () => {
    useSettings({ lbUsername: "some_listener" });
    renderAt("/settings/account");
    await loaded("ListenBrainz account");
    const account = screen.getByRole("region", { name: "ListenBrainz account" });
    expect(within(account).getByText("some_listener")).toBeInTheDocument();
    expect(within(account).queryByRole("textbox")).toBeNull();
  });

  it("holds the import on Data, no page of its own", async () => {
    renderAt("/settings/data");
    const data = await screen.findByRole("region", { name: "Data" });
    expect(within(data).getByLabelText("ListenBrainz export (.zip)")).toBeInTheDocument();
    expect(within(data).queryByRole("link", { name: /import/i })).toBeNull();
  });

  it("shows a page's skeleton while the settings load", async () => {
    server.use(http.get("/api/settings", () => new Promise<never>(() => undefined)));
    renderAt("/settings/timezone");
    expect(await screen.findByText("Loading the settings")).toHaveAttribute("role", "status");
    expect(screen.getByRole("region", { name: "Timezone" })).toBeInTheDocument();
  });

  it("shows an error with the request id and a retry", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    renderAt("/settings/timezone");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("keeps signing out on Account when the settings fail", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    renderAt("/settings/account");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    const account = screen.getByRole("region", { name: "Account" });
    expect(within(account).getByRole("button", { name: "Sign out" })).toBeEnabled();
  });

  it("turns into the guest's page when the session has ended (401)", async () => {
    server.use(http.get("/api/settings", () => problem(401)));
    renderAt("/settings/timezone");
    await waitFor(() => {
      expect(screen.getByRole("link", { name: "Sign in" })).toBeInTheDocument();
    });
    expect(screen.queryByRole("region", { name: "Timezone" })).toBeNull();
  });

  it("signs the admin out from Account and shows the guest's page in place", async () => {
    let deleted = false;
    server.use(
      http.delete("/api/session", ({ request }) => {
        deleted = request.headers.get("X-Cassetta-CSRF") === "1";
        useSession("guest");
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderWithAddress("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/login?next=%2Fsettings%2Faccount",
    );
    expect(deleted).toBe(true);
    expect(address()).toHaveTextContent(/^\/settings\/account$/);
    for (const name of adminRegions) expect(screen.queryByRole("region", { name })).toBeNull();
  });

  it("says when signing out failed, and stays signed in (review finding 3)", async () => {
    server.use(http.delete("/api/session", () => problem(500)));
    renderAt("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await within(account).findByRole("alert")).toHaveTextContent(
      "Couldn't sign out: something went wrong (request id req-500).",
    );
    expect(within(account).getByRole("button", { name: "Sign out" })).toBeEnabled();
  });

  // Settings stays open before setup (docs/design.md): an admin must always be able to sign out.
  it("opens every page before setup is done", async () => {
    useSetup(false);
    renderWithAddress("/settings/account");
    expect(await screen.findByRole("region", { name: "Account" })).toBeInTheDocument();
    expect(address()).toHaveTextContent(/^\/settings\/account$/);
  });
});

describe("SettingsPage for a guest", () => {
  let settingsAsked = false;
  beforeEach(() => {
    settingsAsked = false;
    useSession("guest");
    useSetup(true);
    server.use(
      http.get("/api/settings", () => {
        settingsAsked = true;
        return problem(401);
      }),
    );
  });

  // A session that ends while an import is followed comes back to it after signing in (code review of PR #11).
  it.each([
    ["/settings/data?job=42", "/login?next=%2Fsettings%2Fdata%3Fjob%3D42"],
    ["/settings?job=42#data", "/login?next=%2Fsettings%3Fjob%3D42%23data"],
  ])("signs in from %s back to the same address", async (path, href) => {
    renderAt(path);
    expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute("href", href);
  });

  it.each(["/settings", "/settings/appearance", "/settings/sync", "/settings/account"])(
    "shows the one guest page at %s: Appearance and a way to sign in, nothing of the admin's",
    async (path) => {
      renderAt(path);
      expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
        "href",
        `/login?next=${encodeURIComponent(path)}`,
      );
      expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
      expect(screen.getByRole("region", { name: "Appearance" })).toBeInTheDocument();
      for (const name of adminRegions) expect(screen.queryByRole("region", { name })).toBeNull();
      expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
      expect(screen.queryByRole("navigation", { name: "Settings sections" })).toBeNull();
      expect(document.title).toBe("Settings · Cassetta");
      expect(settingsAsked).toBe(false);
    },
  );

  it("follows the system until a scheme is chosen, then keeps the choice", async () => {
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    expect(within(theme).getByRole("radio", { name: "System" })).toBeChecked();

    await userEvent.click(within(theme).getByRole("radio", { name: "Dark" }));
    expect(document.documentElement).toHaveAttribute("data-scheme", "dark");
    expect(localStorage.getItem(SCHEME_KEY)).toBe("dark");

    await userEvent.click(within(theme).getByRole("radio", { name: "System" }));
    expect(document.documentElement).not.toHaveAttribute("data-scheme");
    expect(localStorage.getItem(SCHEME_KEY)).toBeNull();
  });

  it("shows the stored choice", async () => {
    localStorage.setItem(SCHEME_KEY, "light");
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    await waitFor(() => {
      expect(within(theme).getByRole("radio", { name: "Light" })).toBeChecked();
    });
  });
});
