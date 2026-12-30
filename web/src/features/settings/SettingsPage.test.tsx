import { notifyManager } from "@tanstack/react-query";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useEffect } from "react";
import { useLocation, useNavigate } from "react-router";

import { AppRoutes } from "../../AppRoutes";
import {
  problem,
  sessionEnded,
  settings,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { failRefetch, renderAt } from "../../test/render";
import { rewindCards } from "../../test/rewindCards";
import { server } from "../../test/server";
import { applyLook } from "../../theme/apply";
import { AUTOMATIC } from "../../theme/builtin";
import { CHOICE_KEY, SCHEME_KEY } from "../../theme/stored";

// docs/design.md (Settings): the admin's sections are pages of their own, the index on the left linking them, in
// this order (owner, 2026-12-15, review 7).
const pages = [
  ["appearance", "Appearance", ["Appearance"]],
  ["account", "Account", ["ListenBrainz account", "Change the password", "Account"]],
  ["sync", "Sync", ["Sync with ListenBrainz"]],
  ["schedule", "Schedule", ["Sync schedule"]],
  ["timezone", "Timezone", ["Timezone"]],
  ["guest-access", "Guest access", ["Guest access"]],
  ["rewind", "Rewind", ["Cards on Rewind"]],
  ["cover-art", "Cover art", ["Cover art"]],
  ["data", "Data", ["Data"]],
  ["info", "Info", ["Info"]],
] as const;

// The admin-only pages' addresses: a guest is sent from each to Sign in.
const adminOnly = pages
  .filter(([id]) => id !== "appearance" && id !== "info")
  .map(([id]) => `/settings/${id}`);

const signInTo = (path: string) => `/settings/sign-in?next=${encodeURIComponent(path)}`;

async function typePassword(password = "correct horse battery staple") {
  await userEvent.type(await screen.findByLabelText("Password"), password);
  await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
}

const allRegions = pages.flatMap(([, , regions]) => regions);
const adminRegions = allRegions.filter((name) => name !== "Appearance" && name !== "Info");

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
  applyLook(AUTOMATIC);
});

describe("SettingsPage for the admin", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    useRestore();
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
    expect(account).not.toHaveTextContent(/later version/i); // changing it is an idea, not a promise (ADR-0016)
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

  it("says what guests get of Rewind's cards by the guest access just saved", async () => {
    let stored = settings();
    server.use(
      http.get("/api/settings", () => HttpResponse.json(stored)),
      http.put("/api/settings/guest-access", async ({ request }) => {
        const guestAccess = (await request.json()) as typeof stored.guestAccess;
        const guests = { clock: guestAccess.rewind.listeningHabits ? "shown" : "never" } as const;
        stored = { ...stored, guestAccess, rewindCards: rewindCards([], guests) };
        return HttpResponse.json(guestAccess);
      }),
    );
    renderAt("/settings/rewind");
    const clock = () => screen.getByRole("checkbox", { name: "Listening clock" });
    await waitFor(() => {
      expect(clock()).toHaveAccessibleDescription(/Listening habits is off/);
    });
    const index = () => screen.getByRole("navigation", { name: "Settings sections" });
    await userEvent.click(within(index()).getByRole("link", { name: "Guest access" }));
    await userEvent.click(await screen.findByRole("checkbox", { name: "Listening habits" }));
    await userEvent.click(screen.getByRole("button", { name: "Save guest access" }));
    await screen.findByText("Guest access saved.");
    await userEvent.click(within(index()).getByRole("link", { name: "Rewind" }));
    await waitFor(() => {
      expect(clock()).toHaveAccessibleDescription("Guests: Week, Month, Year and All time");
    });
  });

  it("keeps an unsaved choice when asking for the settings again fails", async () => {
    const { client } = renderAt("/settings/schedule");
    const every = () => screen.getByRole("combobox", { name: "Every" });
    await waitFor(() => {
      expect(every()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.selectOptions(every(), "24");
    server.use(http.get("/api/settings", () => problem(500)));
    await failRefetch(client, ["settings"]);
    expect(every()).toHaveValue("24");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("follows a timezone rebuild to its end across a failed poll", async () => {
    const rebuild = (state: "running" | "ok") =>
      HttpResponse.json(settings({ timezoneRebuild: { state, zone: "Asia/Tokyo" } }));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      server.use(http.get("/api/settings", () => rebuild("running")));
      const { client } = renderAt("/settings/timezone");
      await screen.findByText("Rebuilding local times for Asia/Tokyo…");
      client.setQueryData(["stats", "probe"], "before the rebuild");
      let failed = 0;
      server.use(
        http.get("/api/settings", () => {
          failed++;
          return problem(503);
        }),
      );
      await vi.advanceTimersByTimeAsync(1000);
      await waitFor(() => {
        expect(failed).toBe(1);
        expect(client.getQueryState(["settings"])?.status).toBe("error");
      });
      server.use(http.get("/api/settings", () => rebuild("ok")));
      await vi.advanceTimersByTimeAsync(1000);
      expect(await screen.findByText("Timezone set to Asia/Tokyo.")).toBeInTheDocument();
      await waitFor(() => {
        expect(client.getQueryState(["stats", "probe"])?.isInvalidated).toBe(true);
      });
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps signing out on Account when the settings fail", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    renderAt("/settings/account");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    const account = screen.getByRole("region", { name: "Account" });
    expect(within(account).getByRole("button", { name: "Sign out" })).toBeEnabled();
  });

  it("lands on Sign in when the session has ended (401), to come back", async () => {
    server.use(http.get("/api/settings", () => sessionEnded()));
    renderWithAddress("/settings/timezone");
    await waitFor(() => {
      expect(address().textContent).toBe(signInTo("/settings/timezone"));
    });
    expect(await screen.findByLabelText("Password")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Timezone" })).toBeNull();
  });

  it("has no Sign in tab, and leaves it for its next address", async () => {
    renderWithAddress(signInTo("/settings/sync"));
    await waitFor(() => {
      expect(address().textContent).toBe("/settings/sync");
    });
    const index = await screen.findByRole("navigation", { name: "Settings sections" });
    expect(within(index).queryByRole("link", { name: "Sign in" })).toBeNull();
  });

  it.each([
    ["/settings/sign-in", "/settings/appearance"],
    ["/settings/sign-in?next=https%3A%2F%2Fevil.example", "/"],
  ])("leaves %s for %s", async (from, to) => {
    renderWithAddress(from);
    await waitFor(() => {
      expect(address().textContent).toBe(to);
    });
  });

  it("signs the admin out from Account and lands on Sign in, to come back", async () => {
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
    expect(await screen.findByLabelText("Password")).toBeInTheDocument();
    expect(deleted).toBe(true);
    expect(address().textContent).toBe(signInTo("/settings/account"));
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

  // docs/design.md (Settings): a guest gets the same tabbed layout, with its own tabs.
  it("indexes a guest's tabs: Appearance, Sign in and Info", async () => {
    renderWithAddress("/settings");
    await waitFor(() => {
      expect(address().textContent).toBe("/settings/appearance");
    });
    const index = await screen.findByRole("navigation", { name: "Settings sections" });
    expect(
      within(index)
        .getAllByRole("link")
        .map((a) => [a.textContent, a.getAttribute("href")]),
    ).toEqual([
      ["Appearance", "/settings/appearance"],
      ["Sign in", "/settings/sign-in"],
      ["Info", "/settings/info"],
    ]);
    expect(within(index).getByRole("link", { name: "Appearance" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("region", { name: "Appearance" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(document.title).toBe("Appearance · Settings · Cassetta");
    expect(settingsAsked).toBe(false);
  });

  it("shows the sign-in form on the Sign in tab", async () => {
    renderAt("/settings/sign-in");
    const tab = await screen.findByRole("region", { name: "Sign in" });
    expect(within(tab).getByLabelText("Password")).toBeInTheDocument();
    expect(within(tab).getByRole("button", { name: "Sign in" })).toBeInTheDocument();
    const index = screen.getByRole("navigation", { name: "Settings sections" });
    expect(within(index).getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.queryByRole("region", { name: "Appearance" })).toBeNull();
    expect(document.title).toBe("Sign in · Settings · Cassetta");
  });

  // An admin-only address sends a guest to Sign in, to come back after signing in; nothing of the admin's shows and
  // the admin's settings are never asked for (ADR-0015).
  it.each([
    ...adminOnly.map((path) => [path, signInTo(path)]),
    ["/settings/data?job=42", signInTo("/settings/data?job=42")],
    ["/settings?job=42#data", signInTo("/settings/data?job=42")],
    ["/settings#sync", signInTo("/settings/sync")],
  ])("sends a guest from %s to %s", async (path, to) => {
    renderWithAddress(path);
    await waitFor(() => {
      expect(address().textContent).toBe(to);
    });
    expect(await screen.findByLabelText("Password")).toBeInTheDocument();
    for (const name of adminRegions) expect(screen.queryByRole("region", { name })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
    expect(settingsAsked).toBe(false);
  });

  it("goes back to the admin-only address after signing in", async () => {
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    useSettings();
    useSyncs();
    renderWithAddress("/settings/sync");
    await typePassword();
    // The skeleton has the same region, which the loaded one replaces.
    await waitFor(() => {
      expect(screen.getByRole("region", { name: "Sync with ListenBrainz" })).toBeVisible();
    });
    expect(address().textContent).toBe("/settings/sync");
  });

  // After signing in, the form decides where to go: to setup while it isn't done, in one navigation, without opening
  // the admin-only page first (which would unmount the form and drop its navigation).
  it("goes straight to setup after signing in while setup isn't done", async () => {
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    useSetup(false);
    useSettings();
    useSyncs();
    const visited: string[] = [];
    function Visits() {
      const { pathname } = useLocation();
      useEffect(() => {
        visited.push(pathname);
      }, [pathname]);
      return null;
    }
    renderAt(
      signInTo("/settings/sync"),
      <>
        <AppRoutes />
        <Visits />
      </>,
    );
    await typePassword();
    await waitFor(() => {
      expect(visited).toEqual(["/settings/sign-in", "/setup"]);
    });
  });

  // The tab is held only until the form has led on: signed in with Sign in itself as next, the admin goes on to
  // their own first tab, not back to the guest's form.
  it("leads the admin on when the sign-in's next is Sign in itself", async () => {
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    useSettings();
    useSyncs();
    renderWithAddress(signInTo("/settings/sign-in"));
    await typePassword();
    await waitFor(() => {
      expect(address().textContent).toBe("/settings/appearance");
    });
    const index = screen.getByRole("navigation", { name: "Settings sections" });
    expect(within(index).getByRole("link", { name: "Account" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  // The form's navigation doesn't wait for the page to render the sign-in: on a busy machine it can come first.
  it("leads the admin on when the form was faster than the page", async () => {
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    useSettings();
    useSyncs();
    renderWithAddress(signInTo("/settings/sign-in"));
    await screen.findByLabelText("Password");
    notifyManager.setScheduler((tell) => setTimeout(tell, 200)); // the page hears of every answer later
    try {
      await typePassword();
      await waitFor(() => {
        expect(address().textContent).toBe("/settings/appearance");
      });
    } finally {
      notifyManager.setScheduler((tell) => setTimeout(tell, 0));
    }
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  // The tab is held only until the first navigation: an admin who left it while signing in isn't shown the form on Back.
  it("leads the admin on when they left the tab while signing in and go back", async () => {
    let answer = () => {};
    const waiting = new Promise<void>((resolve) => (answer = resolve));
    server.use(
      http.post("/api/session", async () => {
        await waiting;
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    useSettings();
    useSyncs();
    function Back() {
      const navigate = useNavigate();
      return <button onClick={() => void navigate(-1)}>Browser back</button>;
    }
    renderAt(
      signInTo("/settings/sync"),
      <>
        <AppRoutes />
        <Where />
        <Back />
      </>,
    );
    await typePassword();
    await userEvent.click(screen.getByRole("link", { name: "Info" }));
    expect(address().textContent).toBe("/settings/info");
    answer();
    await waitFor(() => {
      expect(address().textContent).toBe("/settings/sync");
    });
    await userEvent.click(screen.getByRole("button", { name: "Browser back" }));
    await waitFor(() => {
      expect(screen.queryByLabelText("Password")).toBeNull();
      expect(address().textContent).toBe("/settings/sync");
    });
    expect(await screen.findByRole("link", { name: "Account" })).toBeInTheDocument();
  });

  it("says a wrong password on the Sign in tab", async () => {
    server.use(http.post("/api/session", () => problem(401)));
    renderAt("/settings/sign-in");
    await typePassword("nope");
    expect(await screen.findByRole("alert")).toHaveTextContent("Wrong password.");
  });

  it("follows the system until a scheme is chosen, then keeps the choice", async () => {
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    expect(within(theme).getByRole("radio", { name: "System" })).toBeChecked();

    await userEvent.click(within(theme).getByRole("radio", { name: "Dark" }));
    expect(document.documentElement).toHaveAttribute("data-scheme", "dark");
    expect(localStorage.getItem(CHOICE_KEY)).toBe("default-dark");

    await userEvent.click(within(theme).getByRole("radio", { name: "System" }));
    expect(document.documentElement).not.toHaveAttribute("data-scheme");
    expect(localStorage.getItem(CHOICE_KEY)).toBe(AUTOMATIC);
  });

  it("shows the choice made before there were themes", async () => {
    localStorage.setItem(SCHEME_KEY, "light");
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    await waitFor(() => {
      expect(within(theme).getByRole("radio", { name: "Light" })).toBeChecked();
    });
  });
});

// docs/design.md (Settings, Info): the app's name, version, a description, the repository and the license, for every viewer.
describe("Settings › Info", () => {
  beforeEach(() => {
    useSetup(true);
    useSyncs();
    useSettings();
  });
  afterEach(() => {
    document.getElementById("cassetta-bootstrap")?.remove();
  });

  it.each(["admin", "guest"] as const)("tells the %s about the app", async (role) => {
    useSession(role);
    const boot = document.createElement("script");
    boot.type = "application/json";
    boot.id = "cassetta-bootstrap";
    boot.textContent = JSON.stringify({ version: "1.4.2" });
    document.body.append(boot);
    renderAt("/settings/info");
    const info = await screen.findByRole("region", { name: "Info" });
    expect(within(info).getByText("Cassetta")).toBeInTheDocument();
    expect(within(info).getByText("1.4.2")).toBeInTheDocument();
    expect(within(info).getByText(/listening statistics/i)).toBeInTheDocument();
    const repo = within(info).getByRole("link", { name: /github\.com\/tilnp\/cassetta/ });
    expect(repo).toHaveAttribute("href", "https://github.com/tilnp/cassetta");
    expect(repo).toHaveAttribute("rel", "noopener noreferrer");
    const license = within(info).getByRole("link", { name: "MIT" });
    expect(license).toHaveAttribute("href", "https://github.com/tilnp/cassetta/blob/main/LICENSE");
    expect(license).toHaveAttribute("rel", "noopener noreferrer");
    expect(document.title).toBe("Info · Settings · Cassetta");
  });

  it("says dev without a version from the server", async () => {
    useSession("guest");
    renderAt("/settings/info");
    const info = await screen.findByRole("region", { name: "Info" });
    expect(within(info).getByText("dev")).toBeInTheDocument();
  });
});
