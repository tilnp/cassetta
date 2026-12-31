import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import type { Schemas } from "../api/client";
import {
  problem,
  useRewindPeriods,
  useSession,
  useSettings,
  useStoredShortcuts,
  useSyncs,
  useViewer,
} from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";
import { press, shortcutsAre } from "../test/shortcuts";
import { KEY, readAgain } from "./here";
import { ALWAYS, PLACES, SHORTCUTS, type Shortcut } from "./registry";

const dialog = () => screen.getByRole("dialog", { name: "Keyboard shortcuts" });
const closed = () => screen.queryByRole("dialog") === null;

// Every row of the open list, by its group: the text, and the keys as they are printed.
function listed(): Record<string, [string, string][]> {
  const groups = within(dialog())
    .getAllByRole("heading", { level: 3 })
    .map((h) => {
      const rows = [...(h.parentElement?.querySelectorAll("dl > div") ?? [])].map(
        (row): [string, string] => [
          row.querySelector("dt")?.textContent ?? "",
          [...row.querySelectorAll("kbd")]
            .map((k) => (k.querySelector("[aria-hidden]") ?? k).textContent)
            .join("+"),
        ],
      );
      return [h.textContent, rows] as const;
    });
  return Object.fromEntries(groups);
}

const PRINTED: Record<string, string> = {
  ArrowLeft: "←",
  ArrowRight: "→",
  ArrowUp: "↑",
  ArrowDown: "↓",
  Escape: "Esc",
};
const row = (s: Pick<Shortcut, "key" | "shift" | "text">): [string, string] => [
  s.text,
  (s.shift ? "Shift+" : "") +
    (PRINTED[s.key] ?? (s.key.length === 1 ? s.key.toUpperCase() : s.key)),
];
// The registry's rows, as the list must have them for a viewer who has all shortcuts but those of the places left out.
function registered(...without: string[]) {
  const groups = PLACES.map(({ place, title }) => [
    title,
    SHORTCUTS.filter((s) => s.place === place && !without.includes(s.id)).map(row),
  ]).filter(([, rows]) => (rows?.length ?? 0) > 0);
  return Object.fromEntries([
    ...groups,
    ["Always, also when they are off", ALWAYS.map(row)],
  ]) as unknown;
}

const REWIND: Schemas["Viewer"]["rewind"] = [
  { kind: "year", from: "2024" },
  { kind: "month", from: "2024-04" },
];
const ofRewind = SHORTCUTS.filter((s) => s.place === "rewind").map((s) => s.id);

async function open(path = "/about") {
  renderAt(path);
  await shortcutsAre("on");
  await screen.findByRole("heading", { level: 1 });
  await waitFor(() => {
    press("list");
    expect(dialog()).toBeVisible();
  });
}

beforeEach(() => {
  useSession("guest");
  useSettings();
  useSyncs();
  useRewindPeriods();
  useViewer({ rewind: REWIND });
});
afterEach(() => {
  localStorage.clear();
  readAgain();
});

describe("the list of the keyboard shortcuts", () => {
  it.each(["admin", "guest"] as const)(
    "has all of them for the %s who may see all",
    async (role) => {
      useSession(role);
      await open();
      await waitFor(() => {
        expect(listed()).toEqual(registered());
      });
    },
  );

  it("leaves out Rewind for a guest who may not open it", async () => {
    useViewer({ rewind: [], timeframes: ["last-30-days", "all-time"] });
    await open();
    await waitFor(() => {
      expect(Object.keys(listed())).toContain("Overview"); // the viewer is known
    });
    expect(listed()).toEqual(registered("page.rewind", ...ofRewind));
  });

  it("leaves out the time frames for a guest who has one", async () => {
    useViewer({ rewind: REWIND, timeframes: ["all-time"] });
    await open();
    await waitFor(() => {
      expect(Object.keys(listed())).toContain("Rewind");
    });
    expect(listed()).toEqual(registered("overview.previous", "overview.next"));
  });

  it("has what everybody has while the viewer isn't known", async () => {
    server.use(http.get("/api/viewer", () => problem(500)));
    await open();
    expect(listed()).toEqual(
      registered("page.rewind", "overview.previous", "overview.next", ...ofRewind),
    );
  });

  it("names its keys for who can't see them", async () => {
    await open();
    const keys = [...dialog().querySelectorAll("kbd .sr-only")].map((k) => k.textContent);
    expect(new Set(keys)).toEqual(
      new Set(["Question mark", "Left arrow", "Right arrow", "Up arrow", "Down arrow", "Escape"]),
    );
  });

  it("closes on Esc, and the focus is back where it was", async () => {
    renderAt("/about");
    await shortcutsAre("on");
    const link = await screen.findByRole("link", { name: /github/ });
    link.focus();
    expect(press("list")).toBe(false);
    within(dialog()).getByRole("button", { name: "Close" }).focus(); // a browser does it (e2e)
    fireEvent(dialog(), new Event("cancel", { cancelable: true }));
    expect(closed()).toBe(true);
    expect(link).toHaveFocus();
  });

  it("closes with its button and opens again", async () => {
    await open();
    await userEvent.click(within(dialog()).getByRole("button", { name: "Close" }));
    expect(closed()).toBe(true);
    press("list");
    expect(dialog()).toBeVisible();
  });

  it("lets no shortcut through while it is open", async () => {
    await open();
    for (const { id } of SHORTCUTS) {
      expect(press(id)).toBe(true);
      expect(press(id, {}, document.body)).toBe(true);
    }
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("About");
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });

  it("doesn't open over another dialog, nor from a field", async () => {
    renderAt("/settings/sign-in");
    await shortcutsAre("on");
    expect(press("list", {}, await screen.findByLabelText("Password"))).toBe(true);
    const other = document.createElement("dialog");
    other.setAttribute("open", "");
    document.body.append(other);
    expect(press("list", {}, document.body)).toBe(true);
    other.remove();
    expect(closed()).toBe(true);
  });

  it("doesn't open with its key while the shortcuts are off", async () => {
    localStorage.setItem(KEY, "off");
    readAgain();
    renderAt("/about");
    await shortcutsAre("off");
    expect(press("list")).toBe(true);
    expect(closed()).toBe(true);
  });

  it.each(["/about", "/settings/appearance"])(
    "links to the switch, from %s, and closes",
    async (path) => {
      await open(path);
      const link = within(dialog()).getByRole("link", {
        name: "Turn keyboard shortcuts on or off",
      });
      expect(link).toHaveAttribute("href", "/settings/appearance#keyboard-shortcuts");
      await userEvent.click(link);
      await waitFor(() => {
        expect(closed()).toBe(true);
      });
      expect(await screen.findByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
      expect(closed()).toBe(true);
    },
  );
});

describe("the button on the About page", () => {
  const button = () => screen.findByRole("button", { name: "Keyboard shortcuts" });
  const OFF = "Keyboard shortcuts are off.";
  const UNKNOWN = /^They don't work yet/;

  it.each(["admin", "guest"] as const)(
    "opens the list for the %s, and gets the focus back",
    async (role) => {
      useSession(role);
      renderAt("/about");
      await shortcutsAre("on");
      fireEvent.click(await button()); // without the focus, as in Safari
      expect(dialog()).toBeVisible();
      expect(screen.queryByText(OFF)).toBeNull();
      expect(screen.queryByText(UNKNOWN)).toBeNull();
      await userEvent.click(within(dialog()).getByRole("button", { name: "Close" }));
      expect(closed()).toBe(true);
      expect(await button()).toHaveFocus();
    },
  );

  it.each(["admin", "guest"] as const)(
    "says to the %s that they are off, with the way to the switch",
    async (role) => {
      useSession(role);
      if (role === "admin") useStoredShortcuts(false);
      else {
        localStorage.setItem(KEY, "off");
        readAgain();
      }
      renderAt("/about");
      await shortcutsAre("off");
      await userEvent.click(await button());
      expect(within(dialog()).getByText(OFF)).toBeVisible();
      expect(Object.keys(listed())).toContain("Always, also when they are off");
      expect(
        within(dialog()).getByRole("link", { name: /^Turn keyboard shortcuts/ }),
      ).toBeVisible();
    },
  );

  it("opens it too when the server can't be reached, and says that they don't work yet", async () => {
    server.use(http.all("*", () => HttpResponse.error()));
    renderAt("/about");
    await userEvent.click(await button());
    expect(within(dialog()).getByText(UNKNOWN)).toBeVisible();
    expect(Object.keys(listed())).toEqual([
      "On every page",
      "Settings",
      "Always, also when they are off",
    ]);
  });

  it("has a line for touch screens, which may have no keyboard", async () => {
    renderAt("/about");
    await userEvent.click(await button());
    expect(within(dialog()).getByText(/^You need a keyboard for these/)).toHaveClass(
      "hidden",
      "pointer-coarse:block",
    );
  });
});
