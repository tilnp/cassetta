import { act, fireEvent, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { Route, Routes, useLocation } from "react-router";

import { AppRoutes } from "../AppRoutes";
import {
  problem,
  useRewindPeriods,
  useSession,
  useSettings,
  useStoredShortcuts,
  useSyncs,
  useTotals,
  useViewer,
} from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";
import { press, shortcutsAre } from "../test/shortcuts";
import { KEY, readAgain } from "./here";

let visits: string[] = [];
function Where() {
  const { pathname, key } = useLocation();
  const visit = `${pathname} ${key}`;
  if (visits.at(-1) !== visit) visits.push(visit);
  return <output aria-label="address">{pathname}</output>;
}

const app = (path: string) =>
  renderAt(
    path,
    <>
      <AppRoutes />
      <Routes>
        <Route path="*" element={<Where />} />
      </Routes>
    </>,
  );

const link = (name: string) =>
  within(screen.getByRole("navigation", { name: "Main" })).getByRole("link", { name });
const at = () => screen.getByLabelText("address").textContent;

const PAGES = [
  ["page.overview", "Home", "Overview · Cassetta"],
  ["page.rewind", "Rewind", "2025 · Rewind · Cassetta"],
  ["page.settings", "Settings", "Appearance · Settings · Cassetta"],
  ["page.about", "About", "About · Cassetta"],
] as const;

beforeEach(() => {
  visits = [];
  useSession("guest");
  useTotals();
  useSettings();
  useSyncs();
  useRewindPeriods();
  useViewer({ rewind: [{ kind: "year", from: "2024" }] });
});
afterEach(() => {
  localStorage.clear();
  readAgain();
});

describe.each(["guest", "admin"] as const)("the letters of the pages, for the %s", (role) => {
  beforeEach(() => {
    useSession(role);
  });

  it.each(PAGES)("%s does what a click on %s does", async (id, name) => {
    const start = name === "About" ? "/settings" : "/about";
    const clicked = app(start);
    await shortcutsAre("on");
    link(name).focus(); // a mouse does, but in Safari
    fireEvent.click(link(name));
    await vi.waitFor(() => {
      expect(link(name)).toHaveAttribute("aria-current", "page");
    });
    await act(() => new Promise((r) => setTimeout(r, 20)));
    const after = () => [at(), document.title, document.activeElement?.textContent];
    const want = after();
    clicked.unmount();

    app(start);
    await shortcutsAre("on");
    await vi.waitFor(() => {
      expect(link(name)).toBeVisible();
    });
    expect(press(id)).toBe(false);
    await vi.waitFor(() => {
      expect(after()).toEqual(want);
    });
    expect(link(name)).toHaveFocus();
  });
});

describe("a letter", () => {
  it.each(PAGES)("%s names its page in the title", async (id, name, title) => {
    app(name === "About" ? "/" : "/about");
    await shortcutsAre("on");
    await vi.waitFor(() => {
      expect(link(name)).toBeVisible();
    });
    press(id);
    await vi.waitFor(() => {
      expect(document.title).toMatch(name === "Rewind" ? /· Rewind · Cassetta$/ : title);
    });
  });

  it("opens a page once, however long it is held", async () => {
    app("/about");
    await shortcutsAre("on");
    const before = visits.length;
    press("page.settings");
    for (let i = 0; i < 5; i++) expect(press("page.settings", { repeat: true })).toBe(false);
    await vi.waitFor(() => {
      expect(at()).toBe("/settings/appearance");
    });
    expect(visits.length - before).toBe(2); // /settings, which leads to its first tab
  });

  it("for Rewind does nothing for a guest who may not open it, and is the browser's", async () => {
    useViewer({ rewind: [] });
    app("/about");
    await shortcutsAre("on");
    expect(press("page.rewind")).toBe(true);
    expect(at()).toBe("/about");
  });

  it("does nothing while the shortcuts are off", async () => {
    localStorage.setItem(KEY, "off");
    readAgain();
    app("/about");
    await shortcutsAre("off");
    for (const [id] of PAGES) expect(press(id)).toBe(true);
    expect(at()).toBe("/about");
  });

  it("does nothing for the admin who has them off, whatever the browser's guests have", async () => {
    useSession("admin");
    useStoredShortcuts(false);
    localStorage.setItem(KEY, "on");
    app("/about");
    await shortcutsAre("off");
    for (const [id] of PAGES) expect(press(id)).toBe(true);
    expect(at()).toBe("/about");
  });

  it("does nothing until the setting is known", async () => {
    useSession("admin");
    let answer: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      answer = r;
    });
    server.use(
      http.get("/api/settings/keyboard-shortcuts", async () => {
        await held;
        return HttpResponse.json({ enabled: true });
      }),
    );
    app("/about");
    await vi.waitFor(() => {
      expect(link("Settings")).toBeVisible();
    });
    for (const [id] of PAGES) expect(press(id)).toBe(true);
    expect(at()).toBe("/about");
    answer();
    await shortcutsAre("on");
    press("page.settings");
    await vi.waitFor(() => {
      expect(at()).toBe("/settings/appearance");
    });
  });

  it.each(["/api/session", "/api/settings/keyboard-shortcuts"])(
    "does nothing while %s fails",
    async (path) => {
      useSession("admin");
      server.use(http.get(path, () => problem(500)));
      app("/about");
      await act(() => new Promise((r) => setTimeout(r, 50)));
      expect(document.querySelector("[data-shortcuts]")).toHaveAttribute(
        "data-shortcuts",
        "unknown",
      );
      for (const [id] of PAGES) expect(press(id)).toBe(true);
      expect(at()).toBe("/about");
    },
  );

  // Chromium sends one when a password manager or the autofill fills a field.
  it("isn't a key event without a key", async () => {
    const errors = vi.fn((e: ErrorEvent) => {
      e.preventDefault();
    });
    window.addEventListener("error", errors);
    app("/about");
    await shortcutsAre("on");
    fireEvent(document.body, new Event("keydown", { bubbles: true, cancelable: true }));
    window.removeEventListener("error", errors);
    expect(errors).not.toHaveBeenCalled();
  });

  it("does nothing under a dialog, and types into a field", async () => {
    app("/settings/sign-in");
    await shortcutsAre("on");
    const field = await screen.findByLabelText("Password");
    expect(press("page.about", {}, field)).toBe(true);
    const dialog = document.createElement("dialog");
    dialog.setAttribute("open", "");
    document.body.append(dialog);
    expect(press("page.about", {}, document.body)).toBe(true);
    dialog.remove();
    expect(at()).toBe("/settings/sign-in");
    expect(press("page.about", {}, document.body)).toBe(false);
  });
});
