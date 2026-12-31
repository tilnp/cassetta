// @vitest-environment-options { "url": "http://cassetta.lan:8080/" }
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import {
  problem,
  sessionEnded,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { sessionKey } from "../../api/session";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { unsavedNow } from "../../unsaved/state";

const CURRENT = "the admin's password";
const NEXT = "another password, longer";
const DONE = "Password changed. All other devices are signed out.";

const card = () => screen.findByRole("region", { name: "Change the password" });
const field = (name: string) => screen.getByLabelText(name);
const fields = () => ["Current password", "New password", "Repeat the password"].map(field);

interface Typed {
  current?: string;
  next?: string;
  repeat?: string;
}

async function fill({ current = CURRENT, next = NEXT, repeat = next }: Typed = {}) {
  await card();
  await userEvent.type(field("Current password"), current);
  await userEvent.type(field("New password"), next);
  await userEvent.type(field("Repeat the password"), repeat);
  await submit();
}

async function submit() {
  await userEvent.click(within(await card()).getByRole("button", { name: "Change the password" }));
}

// answers has the server answer the changes with these, one after the other, and collects what it was sent.
function answers(...responses: (() => HttpResponse<null | object> | Response)[]) {
  const sent: unknown[] = [];
  server.use(
    http.put("/api/settings/password", async ({ request }) => {
      sent.push({ csrf: request.headers.get("X-Cassetta-CSRF"), body: await request.json() });
      const next = responses.shift();
      if (!next) throw new Error("asked once too often");
      return next();
    }),
  );
  return sent;
}

const changed = () => HttpResponse.json({ role: "admin" });
const refused = (path: string, rule: string) => () =>
  problem(400, {}, { errors: [{ path, rule }] });

describe("changing the password", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
  });

  it("sends both passwords, says that it is done, and empties the fields", async () => {
    const sent = answers(changed);
    renderAt("/settings/account");
    await fill();
    expect(await within(await card()).findByText(DONE)).toHaveAttribute("role", "status");
    expect(sent).toEqual([{ csrf: "1", body: { currentPassword: CURRENT, newPassword: NEXT } }]);
    for (const input of fields()) expect(input).toHaveValue("");
    await userEvent.type(field("Current password"), "x"); // the next change begins
    expect(screen.queryByText(DONE)).toBeNull();
  });

  // A password manager fills in the current one by itself: leaving must not ask then (ADR-0005).
  it("has something unsaved only with a new password or its repetition", async () => {
    renderAt("/settings/account");
    await card();
    expect(unsavedNow()).toBe("nothing");
    await userEvent.type(field("Current password"), CURRENT);
    expect(unsavedNow()).toBe("nothing");
    for (const name of ["New password", "Repeat the password"]) {
      await userEvent.type(field(name), "x");
      expect(unsavedNow()).toBe("changed");
      await userEvent.clear(field(name));
      expect(unsavedNow()).toBe("nothing");
    }
  });

  it("has nothing unsaved once it is changed, but does when it is refused", async () => {
    let answer: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      answer = r;
    });
    answers(refused("/currentPassword", "wrongPassword"), changed);
    renderAt("/settings/account");
    await fill();
    await waitFor(() => {
      expect(field("Current password")).toBeInvalid();
    });
    expect(unsavedNow()).toBe("changed");
    server.use(
      http.put("/api/settings/password", async () => {
        await held;
        return changed();
      }),
    );
    await submit();
    await waitFor(() => {
      expect(unsavedNow()).toBe("saving");
    });
    answer();
    await within(await card()).findByText(DONE);
    expect(unsavedNow()).toBe("nothing");
  });

  it("keeps what was typed into it while it was being changed", async () => {
    let answer: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      answer = r;
    });
    server.use(
      http.put("/api/settings/password", async () => {
        await held;
        return changed();
      }),
    );
    renderAt("/settings/account");
    await fill();
    await userEvent.type(field("New password"), "!");
    expect(unsavedNow()).toBe("changed-since");
    answer();
    await waitFor(() => {
      expect(unsavedNow()).toBe("changed");
    });
    expect(field("New password")).toHaveValue(`${NEXT}!`);
    expect(field("Repeat the password")).toHaveValue("");
    expect(screen.queryByText(DONE)).toBeNull();
  });

  it("tells the browser's password manager which password is which", async () => {
    renderAt("/settings/account");
    await card();
    expect(fields().map((i) => [i.getAttribute("type"), i.getAttribute("autocomplete")])).toEqual([
      ["password", "current-password"],
      ["password", "new-password"],
      ["password", "new-password"],
    ]);
  });

  // A 401 would mean that the session has ended, and lead to the sign-in: this one is a refused field.
  it("keeps the page when the current password is wrong, with the error at its field", async () => {
    answers(refused("/currentPassword", "wrongPassword"), changed);
    renderAt("/settings/account");
    await fill({ current: "wrong" });
    await waitFor(() => {
      expect(field("Current password")).toHaveFocus();
    });
    expect(field("Current password")).toBeInvalid();
    expect(field("Current password")).toHaveAccessibleDescription("Wrong password.");
    expect(field("New password")).toHaveValue(NEXT);
    expect(field("New password")).not.toHaveAttribute("aria-invalid");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText(DONE)).toBeNull();
    await userEvent.clear(field("Current password"));
    await userEvent.type(field("Current password"), `${CURRENT}{Enter}`);
    expect(await screen.findByText(DONE)).toBeInTheDocument();
  });

  it.each([
    ["minLength", "At least 15 characters."],
    ["maxLength", "At most 1,024 characters."],
    ["pattern", "It has a character that can't be used. Try another password."],
    ["samePassword", "This is your current password. Choose another one."],
  ])("says why the new password is refused: %s", async (rule, text) => {
    answers(refused("/newPassword", rule));
    renderAt("/settings/account");
    await fill();
    await waitFor(() => {
      expect(field("New password")).toHaveFocus();
    });
    expect(field("New password")).toHaveAccessibleDescription(`15 to 1,024 characters. ${text}`);
    expect(field("Current password")).toHaveValue(CURRENT);
    expect(field("Current password")).not.toHaveAttribute("aria-invalid");
  });

  it("sends nothing while the two new passwords differ", async () => {
    const sent = answers(changed);
    renderAt("/settings/account");
    await fill({ repeat: "something else" });
    expect(field("Repeat the password")).toHaveFocus();
    expect(field("Repeat the password")).toHaveAccessibleDescription("The two passwords differ.");
    expect(sent).toEqual([]);
    await userEvent.clear(field("Repeat the password"));
    await userEvent.type(field("Repeat the password"), `${NEXT}{Enter}`);
    expect(await screen.findByText(DONE)).toBeInTheDocument();
  });

  it.each([
    [
      "too many wrong passwords",
      () => problem(429, { "Retry-After": "12" }),
      "Too many wrong passwords. Try again in 12 seconds.",
    ],
    ["too many, without a time", () => problem(429), "Too many wrong passwords. Try again later."],
    [
      "a busy server",
      () => problem(503),
      "Cassetta is busy, and nothing was changed. Try again in a moment.",
    ],
    // The answer may be all that got lost.
    [
      "no network",
      () => HttpResponse.error(),
      "No answer from Cassetta, so the password may be changed or not. Check your connection and try again.",
    ],
    // A reverse proxy's own error: Cassetta's answer got lost behind it.
    [
      "a proxy's 502",
      () => new Response("<html>Bad Gateway</html>", { status: 502 }),
      "No answer from Cassetta, so the password may be changed or not. Check your connection and try again.",
    ],
    ["anything else", () => problem(500), "Something went wrong (request id req-500)."],
  ])("says what failed, and keeps what was typed: %s", async (_, answer, text) => {
    answers(answer, changed);
    renderAt("/settings/account");
    await fill();
    expect(await screen.findByRole("alert")).toHaveTextContent(text);
    expect(fields().map((i) => (i as HTMLInputElement).value)).toEqual([CURRENT, NEXT, NEXT]);
    await submit();
    expect(await screen.findByText(DONE)).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // set-password on the server, or a change in another browser.
  it("leads to the sign-in when the session has ended", async () => {
    answers(() => sessionEnded());
    renderAt("/settings/account");
    await fill();
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    expect(screen.queryByLabelText("New password")).toBeNull();
  });

  // Another tab was faster: the request had the old cookie, but the browser has a new one.
  it("stays when only the session it was sent with has ended", async () => {
    answers(() => problem(401), changed);
    renderAt("/settings/account");
    await fill();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Your session was replaced meanwhile, so this changed nothing. Try again.",
    );
    expect(field("New password")).toHaveValue(NEXT);
    await submit();
    expect(await screen.findByText(DONE)).toBeInTheDocument();
  });

  it("tells the browser's other tabs before and after", async () => {
    answers(changed);
    const heard: unknown[] = [];
    const other = new BroadcastChannel("cassetta-session");
    other.onmessage = (e) => heard.push(e.data);
    renderAt("/settings/account");
    await fill();
    await waitFor(() => {
      expect(heard).toEqual(["renewing", "renewed"]);
    });
    other.close();
  });

  // Once the server has the new password, the old cookie is a guest's, until the answer brings the new one.
  it("isn't misled by a check that is answered as a guest's meanwhile", async () => {
    const { client } = renderAt("/settings/account");
    let answer: () => void = () => undefined;
    server.use(
      http.put("/api/settings/password", async () => {
        await new Promise<void>((done) => {
          answer = done;
        });
        return changed();
      }),
    );
    await fill();
    useSession("guest");
    await act(async () => {
      await client.refetchQueries({ queryKey: sessionKey });
      await new Promise((r) => setTimeout(r, 50)); // time to leave the page, if it believed that
    });
    useSession("admin");
    answer();
    expect(await screen.findByText(DONE)).toBeInTheDocument();
  });

  it("works when the settings can't be read", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    answers(changed);
    renderAt("/settings/account");
    await fill();
    expect(await screen.findByText(DONE)).toBeInTheDocument();
  });

  // This file's address is http://cassetta.lan:8080 (the first line).
  it("warns over plain HTTP above the fields, as the setup page does", async () => {
    useSetup(true, { secureCookies: true });
    renderAt("/settings/account");
    const warning = within(await card()).getByText(/This page isn't encrypted\./);
    expect(warning.closest("p")).toHaveTextContent(
      /^This page isn't encrypted\. Others on the network can read the passwords, and/,
    );
    expect(warning.compareDocumentPosition(field("Current password"))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("doesn't warn with CASSETTA_SECURE_COOKIES=false", async () => {
    renderAt("/settings/account");
    await card();
    expect(screen.queryByText(/encrypted/)).toBeNull();
  });
});

it("is not for a guest", async () => {
  useSession("guest");
  useSetup(true);
  renderAt("/settings/account");
  expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
  expect(screen.queryByLabelText("New password")).toBeNull();
});
