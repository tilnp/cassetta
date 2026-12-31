import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { switchRole } from "../../api/session";
import {
  problem,
  useSession,
  useSettings,
  useSyncs,
  useStoredShortcuts,
} from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { press, shortcutsAre } from "../../test/shortcuts";
import { KEY, readAgain } from "../../shortcuts/here";

const box = () => screen.findByRole("checkbox", { name: "Keyboard shortcuts" });
const card = () => screen.getByRole("region", { name: "Keyboard shortcuts" });
const PATH = "/settings/appearance";
const WITH_FOCUS = `${PATH}#keyboard-shortcuts`;

beforeEach(() => {
  useSettings();
  useSyncs();
});
afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
  readAgain();
});

// The list is the page's own way to see whether the shortcuts work.
const listOpens = () => {
  press("list", {}, document.body);
  return screen.queryByRole("dialog") !== null;
};

describe("a guest's switch", () => {
  beforeEach(() => {
    useSession("guest");
  });

  it("is on at first, and counts at once, in this browser", async () => {
    const asked: string[] = [];
    server.events.on("request:start", ({ request }) => asked.push(new URL(request.url).pathname));
    renderAt(PATH);
    await shortcutsAre("on");
    expect(await box()).toBeChecked();
    await userEvent.click(await box());
    expect(await box()).not.toBeChecked();
    await shortcutsAre("off");
    expect(localStorage.getItem(KEY)).toBe("off");
    expect(listOpens()).toBe(false);
    await userEvent.click(await box());
    await shortcutsAre("on");
    expect(localStorage.getItem(KEY)).toBe("on");
    expect(listOpens()).toBe(true);
    expect(within(card()).getByText("This is kept in this browser only.")).toBeVisible();
    expect(asked).not.toContain("/api/settings/keyboard-shortcuts");
    server.events.removeAllListeners();
  });

  it("says when the browser doesn't keep it", async () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("no", "QuotaExceededError");
    });
    renderAt(PATH);
    await userEvent.click(await box());
    await shortcutsAre("off");
    expect(within(card()).getByText(/^This browser keeps nothing/)).toBeVisible();
  });
});

describe("the admin's switch", () => {
  beforeEach(() => {
    useSession("admin");
  });

  it("shows what is stored, and stores a change at once, with nothing in the browser", async () => {
    const { requests, stored } = useStoredShortcuts(false);
    renderAt(PATH);
    await waitFor(async () => {
      expect(await box()).toBeEnabled();
    });
    expect(await box()).not.toBeChecked();
    await userEvent.click(await box());
    await shortcutsAre("on");
    expect(await box()).toBeChecked();
    expect(stored.enabled).toBe(true);
    expect(requests.filter((r) => r.startsWith("PUT"))).toHaveLength(1);
    expect(localStorage.getItem(KEY)).toBeNull();
    expect(within(card()).getByText(/Guests choose for themselves/)).toBeVisible();
  });

  // An import can hold the database for many seconds.
  it("off counts from the click on, not only once it is stored; on waits for it", async () => {
    let answer: (response: Response) => void = () => undefined;
    server.use(
      http.put(
        "/api/settings/keyboard-shortcuts",
        () =>
          new Promise<Response>((r) => {
            answer = r;
          }),
      ),
    );
    renderAt(PATH);
    await shortcutsAre("on");
    await userEvent.click(await box());
    await shortcutsAre("off");
    expect(listOpens()).toBe(false);
    // Another page and back: still off, and shown so.
    await userEvent.click(screen.getByRole("link", { name: "Account" }));
    await userEvent.click(screen.getByRole("link", { name: "Appearance" }));
    expect(await box()).not.toBeChecked();
    answer(HttpResponse.json({ enabled: false }));
    await waitFor(async () => {
      expect(await box()).not.toBeChecked();
    });
    await shortcutsAre("off");

    await userEvent.click(await box());
    expect(await box()).toBeChecked();
    await shortcutsAre("off");
    await waitFor(async () => {
      answer(HttpResponse.json({ enabled: true }));
      await shortcutsAre("on");
    });
  });

  it("goes back when it can't be stored, and says so; the shortcuts stay as they were", async () => {
    server.use(http.put("/api/settings/keyboard-shortcuts", () => problem(500)));
    renderAt(PATH);
    await waitFor(async () => {
      expect(await box()).toBeEnabled();
    });
    await userEvent.click(await box());
    expect(await within(card()).findByRole("alert")).toHaveTextContent(/^Something went wrong/);
    expect(await box()).toBeChecked();
    await shortcutsAre("on");
  });

  it("can't be used until it is known, and offers to ask again when that failed", async () => {
    let fails = true;
    server.use(
      http.get("/api/settings/keyboard-shortcuts", () =>
        fails ? problem(500) : HttpResponse.json({ enabled: false }),
      ),
    );
    renderAt(PATH);
    const retry = await screen.findByRole("button", { name: /again|retry/i });
    expect(screen.queryByRole("checkbox", { name: "Keyboard shortcuts" })).toBeNull();
    fails = false;
    await userEvent.click(retry);
    expect(await box()).not.toBeChecked();
  });
});

describe("the way from the list to the switch", () => {
  it.each([
    ["admin", "/about"],
    ["admin", PATH],
    ["guest", "/about"],
    ["guest", PATH],
  ] as const)("puts the %s's focus on it, from %s", async (role, from) => {
    useSession(role);
    renderAt(from);
    await shortcutsAre("on");
    for (let i = 0; i < 2; i++) {
      press("list", {}, document.body);
      await userEvent.click(await screen.findByRole("link", { name: /^Turn keyboard shortcuts/ }));
      await waitFor(async () => {
        expect(await box()).toHaveFocus();
      });
      expect(screen.queryByRole("dialog")).toBeNull();
      (document.activeElement as HTMLElement).blur(); // and again, now from the page with the switch
    }
  });

  it("waits until the admin's is known", async () => {
    useSession("admin");
    let answer: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      answer = r;
    });
    server.use(
      http.get("/api/settings/keyboard-shortcuts", async () => {
        await held;
        return HttpResponse.json({ enabled: false });
      }),
    );
    renderAt(WITH_FOCUS);
    await screen.findByRole("heading", { level: 1, name: "Settings" });
    answer();
    await waitFor(async () => {
      expect(await box()).toHaveFocus();
    });
  });

  // As after a restore, or a sign-out in another tab: the card is a new one, at the same address.
  it("doesn't take the focus again when the card comes back", async () => {
    useSession("admin");
    const { client } = renderAt("/about");
    await shortcutsAre("on");
    press("list", {}, document.body);
    await userEvent.click(await screen.findByRole("link", { name: /^Turn keyboard shortcuts/ }));
    await waitFor(async () => {
      expect(await box()).toHaveFocus();
    });
    const before = await box();
    act(() => {
      switchRole(client, { role: "guest" });
    });
    await waitFor(async () => {
      expect(await box()).not.toBe(before);
    });
    expect(await box()).not.toHaveFocus();
  });

  it("takes no focus on the page without it", async () => {
    useSession("guest");
    renderAt(PATH);
    await box();
    expect(document.body).toHaveFocus();
  });
});
