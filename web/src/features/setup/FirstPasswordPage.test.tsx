// @vitest-environment-options { "url": "http://cassetta.lan:8080/" }
import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";

import { setupKey } from "../../api/setup";
import {
  problem,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
  useTotals,
} from "../../test/handlers";
import { renderAt, resetTab, showTab } from "../../test/render";
import { server } from "../../test/server";
import { press, shortcutsAre } from "../../test/shortcuts";

afterEach(resetTab);

const CODE = "0123-4567-89AB-CDEF-GHJK-MNPQ";
const PASSWORD = "the admin's password";

const field = (name: string) => screen.getByLabelText(name);

async function fill({ code = CODE, repeat = PASSWORD } = {}) {
  await userEvent.type(await screen.findByLabelText("Setup code"), code);
  await userEvent.type(field("New password"), PASSWORD);
  await userEvent.type(field("Repeat the password"), repeat);
  await userEvent.click(screen.getByRole("button", { name: "Set the password" }));
}

// answers has the server answer the code and the password with these, one after the other, and collects what it was sent.
function answers(...responses: (() => HttpResponse<null | object> | Response)[]) {
  const sent: unknown[] = [];
  server.use(
    http.post("/api/setup/password", async ({ request }) => {
      sent.push(await request.json());
      const next = responses.shift();
      if (!next) throw new Error("asked once too often");
      return next();
    }),
  );
  return sent;
}

// useSet is the answer of a server that has taken the password and signed the browser in.
const useSet = () => {
  useSession("admin");
  useSetup(false);
  return HttpResponse.json({ role: "admin" });
};

describe("the first password", () => {
  beforeEach(() => {
    useSession("guest");
    useSetup(false, { passwordNeeded: true });
    useRestore();
  });

  // Every other page leads back here with the fields empty, and Settings, with the switch, too.
  it("has no keyboard shortcuts, which would empty the fields", async () => {
    renderAt("/setup");
    await shortcutsAre("on");
    await userEvent.type(await screen.findByLabelText("Setup code"), CODE);
    for (const id of ["page.overview", "page.settings", "page.about", "list"] as const)
      expect(press(id, {}, document.body)).toBe(true);
    await act(() => new Promise((r) => setTimeout(r, 20)));
    expect(field("Setup code")).toHaveValue(CODE);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // Until a password is set there is nothing else to see, for nobody.
  it.each([
    "/",
    "/rewind",
    "/rewind/2025",
    "/login",
    "/settings",
    "/settings/account",
    "/settings/info",
    "/about",
    "/import",
    "/setup",
    "/none",
  ])("is what every visitor gets, at %s", async (path) => {
    server.use(
      http.get("/api/*", ({ request }) => {
        const known = ["/api/session", "/api/setup", "/api/viewer"];
        return known.includes(new URL(request.url).pathname) ? undefined : problem(503);
      }),
    );
    renderAt(path);
    expect(await screen.findByLabelText("Setup code")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Set up Cassetta" })).toBeInTheDocument();
    expect(screen.queryByLabelText("ListenBrainz username")).toBeNull();
  });

  it("sends the code and the password, then goes on with the username", async () => {
    const sent = answers(useSet);
    renderAt("/");
    await fill();
    const username = await screen.findByLabelText("ListenBrainz username");
    expect(sent).toEqual([{ code: CODE, password: PASSWORD }]);
    await waitFor(() => {
      expect(username).toHaveFocus(); // the button that had it is gone
    });
    expect(screen.getByRole("region", { name: "Restore a backup" })).toBeInTheDocument();
    expect(screen.queryByLabelText("Setup code")).toBeNull();
  });

  it("asks for the code again when it is wrong, and keeps the password", async () => {
    answers(() => problem(401), useSet);
    renderAt("/setup");
    await fill({ code: "WRONG" });
    await waitFor(() => {
      expect(field("Setup code")).toHaveFocus();
    });
    expect(field("Setup code")).toHaveAccessibleDescription(
      "Wrong code. After a restart, Cassetta logs a new one.",
    );
    expect(field("Setup code")).toBeInvalid();
    expect(field("New password")).toHaveValue(PASSWORD);
    expect(field("New password")).not.toHaveAttribute("aria-invalid");
    await userEvent.clear(field("Setup code"));
    await userEvent.type(field("Setup code"), `${CODE}{Enter}`);
    expect(await screen.findByLabelText("ListenBrainz username")).toBeInTheDocument();
  });

  it.each([
    ["minLength", "At least 15 characters."],
    ["maxLength", "At most 1,024 characters."],
    ["pattern", "It has a character that can't be used. Try another password."],
  ])("says why a password is refused: %s", async (rule, text) => {
    answers(() => problem(400, {}, { errors: [{ path: "/password", rule }] }));
    renderAt("/setup");
    await fill();
    await waitFor(() => {
      expect(field("New password")).toHaveFocus();
    });
    expect(field("New password")).toHaveAccessibleDescription(`15 to 1,024 characters. ${text}`);
    expect(field("Setup code")).toHaveValue(CODE);
    expect(field("Setup code")).not.toHaveAttribute("aria-invalid");
  });

  it("sends nothing while the two passwords differ", async () => {
    const sent = answers(useSet);
    renderAt("/setup");
    await fill({ repeat: "another password" });
    expect(field("Repeat the password")).toHaveFocus();
    expect(field("Repeat the password")).toHaveAccessibleDescription("The two passwords differ.");
    expect(sent).toEqual([]);
    await userEvent.clear(field("Repeat the password"));
    await userEvent.type(field("Repeat the password"), `${PASSWORD}{Enter}`);
    expect(await screen.findByLabelText("ListenBrainz username")).toBeInTheDocument();
  });

  it.each([
    [
      "too many wrong codes",
      () => problem(429, { "Retry-After": "12" }),
      "Too many wrong codes. Try again in 12 seconds.",
    ],
    ["too many, without a time", () => problem(429), "Too many wrong codes. Try again later."],
    ["a busy server", () => problem(503), "Cassetta is busy. Try again in a moment."],
    [
      "no network",
      () => HttpResponse.error(),
      "Can't reach Cassetta. Check your connection and try again.",
    ],
    ["anything else", () => problem(500), "Something went wrong. Try again."],
  ])("says what failed, and keeps what was typed: %s", async (_, answer, text) => {
    answers(answer, useSet);
    renderAt("/setup");
    await fill();
    expect(await screen.findByRole("alert")).toHaveTextContent(text);
    expect(screen.getByRole("alert")).not.toHaveTextContent("req-");
    expect(field("Setup code")).toHaveValue(CODE);
    expect(field("New password")).toHaveValue(PASSWORD);
    await userEvent.click(screen.getByRole("button", { name: "Set the password" }));
    expect(await screen.findByLabelText("ListenBrainz username")).toBeInTheDocument();
  });

  // Another browser was faster, or somebody ran set-password on the server.
  it("leads to the sign-in when a password is set by now (409)", async () => {
    answers(() => {
      useSetup(false);
      return problem(409);
    });
    renderAt("/setup");
    await fill();
    expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("goes on in the browser's other tabs too", async () => {
    answers(useSet);
    renderAt("/setup");
    await screen.findByLabelText("Setup code");
    useSession("admin");
    useSetup(false);
    const other = new BroadcastChannel("cassetta-session");
    act(() => {
      other.postMessage("signed-in");
    });
    expect(await screen.findByLabelText("ListenBrainz username")).toBeInTheDocument();
    other.close();
  });

  // Without an answer nobody knows whether there is a password to sign in with.
  it("says so when the status can't be read, and tries again", async () => {
    server.use(http.get("/api/setup", () => problem(503)));
    renderAt("/setup");
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 1, name: "Sign in" })).toBeNull();
    useSetup(false, { passwordNeeded: true });
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByLabelText("Setup code")).toBeInTheDocument();
  });

  it("keeps that error, and its button, while the status is asked for again", async () => {
    server.use(http.get("/api/setup", () => problem(503)));
    const { client } = renderAt("/setup");
    const again = await screen.findByRole("button", { name: "Try again" });
    let asked = 0;
    server.use(
      http.get("/api/setup", async () => {
        asked++;
        await delay("infinite");
      }),
    );
    showTab(true);
    await waitFor(() => {
      expect(asked).toBe(1);
    });
    expect(client.getQueryState(setupKey)?.status).toBe("pending");
    expect(again).toBeInTheDocument();
  });

  it("tells the browser's other tabs", async () => {
    answers(useSet);
    const heard: unknown[] = [];
    const other = new BroadcastChannel("cassetta-session");
    other.onmessage = (e) => heard.push(e.data);
    renderAt("/setup");
    await fill();
    await waitFor(() => {
      expect(heard).toEqual(["signed-in"]);
    });
    other.close();
  });

  // This file's address is http://cassetta.lan:8080 (the first line).
  describe("over plain HTTP", () => {
    it("warns above the fields", async () => {
      useSetup(false, { passwordNeeded: true, secureCookies: true });
      renderAt("/setup");
      const code = await screen.findByLabelText("Setup code");
      const warning = screen.getByText(/This page isn't encrypted\./);
      expect(warning.compareDocumentPosition(code)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
      expect(screen.getByText(/Open Cassetta at its https address instead\./)).toBeVisible();
    });

    it("doesn't warn with CASSETTA_SECURE_COOKIES=false", async () => {
      renderAt("/setup");
      await screen.findByLabelText("Setup code");
      expect(screen.queryByText(/encrypted|Safari/)).toBeNull();
    });
  });
});

// The password is stored, then the browser is closed: whoever comes back signs in and goes on, and is never asked for a code again.
describe("a setup interrupted after the password", () => {
  beforeEach(() => {
    useSession("guest");
    useSetup(false);
    useRestore();
  });

  it.each(["/", "/rewind", "/setup", "/none"])(
    "leads a visitor at %s to the sign-in",
    async (path) => {
      useTotals();
      server.use(
        http.post("/api/session", () => {
          useSession("admin");
          return HttpResponse.json({ role: "admin" });
        }),
      );
      renderAt(path);
      expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
      expect(screen.queryByLabelText("Setup code")).toBeNull();
      await userEvent.type(field("Password"), PASSWORD);
      await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
      expect(await screen.findByLabelText("ListenBrainz username")).toBeInTheDocument();
    },
  );

  // The admin finishes the setup in another browser, which can't tell this one.
  it("lets a visitor who was waiting in, once the setup is done", async () => {
    useTotals();
    const { client } = renderAt("/");
    expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
    useSetup(true);
    showTab(true);
    await waitFor(() => {
      expect(client.getQueryData(setupKey)).toMatchObject({ complete: true });
    });
    await userEvent.click(screen.getByRole("link", { name: "Home" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  it("asks once a minute whether the setup is done, and no longer once it is", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const { client } = renderAt("/login");
      await screen.findByRole("heading", { level: 1, name: "Sign in" });
      useSetup(true);
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      await waitFor(() => {
        expect(client.getQueryData(setupKey)).toMatchObject({ complete: true });
      });
      useSetup(false);
      showTab(true);
      await act(() => vi.advanceTimersByTimeAsync(120_000));
      expect(client.getQueryData(setupKey)).toMatchObject({ complete: true });
    } finally {
      vi.useRealTimers();
    }
  });

  it("leaves Settings open", async () => {
    useSettings();
    useSyncs();
    renderAt("/settings/appearance");
    expect(await screen.findByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
  });
});
