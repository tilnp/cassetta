import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { Link } from "react-router";

import { switchRole } from "../api/session";
import {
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
import { useUnsaved, type Unsaved } from "./state";
import { UnsavedGuard } from "./UnsavedGuard";

const question = () => screen.queryByRole("dialog", { name: "Discard unsaved changes?" });
const dialog = () => screen.getByRole("dialog", { name: "Discard unsaved changes?" });
const answer = (name: string) => userEvent.click(within(dialog()).getByRole("button", { name }));
const covers = () => screen.getByRole("checkbox", { name: "Show covers" });
const link = (name: string, nav = "Settings sections") =>
  within(screen.getByRole("navigation", { name: nav })).getByRole("link", { name });

beforeEach(() => {
  useSession("admin");
  useSettings();
  useSyncs();
  useTotals();
  useViewer();
  useRewindPeriods();
  useStoredShortcuts();
});

// open shows Settings › Cover art, with Data before it and Sync after it in the history.
async function open() {
  const page = renderAt("/settings/data");
  await shortcutsAre("on");
  const go = async (to: string | number) => {
    await act(async () => {
      await (typeof to === "number" ? page.router.navigate(to) : page.router.navigate(to));
    });
  };
  await go("/settings/cover-art");
  await go("/settings/sync");
  await go(-1);
  await waitFor(() => {
    expect(covers()).toBeEnabled();
  });
  const address = () => page.router.state.location.pathname;
  expect(address()).toBe("/settings/cover-art");
  return { ...page, go, address };
}

type Opened = Awaited<ReturnType<typeof open>>;

// Every way to leave the page inside the app, where it leads, and what has the focus there.
const WAYS: [string, (page: Opened) => unknown, string, () => HTMLElement | null][] = [
  [
    "a click in the navigation",
    () => userEvent.click(link("Home", "Main")),
    "/",
    () => link("Home", "Main"),
  ],
  [
    "a click on another section",
    () => userEvent.click(link("Schedule")),
    "/settings/schedule",
    () => link("Schedule"),
  ],
  ["a page's shortcut", () => press("page.about"), "/about", () => link("About", "Main")],
  ["a section's shortcut", () => press("settings.next"), "/settings/data", () => link("Data")],
  ["Back", ({ go }) => go(-1), "/settings/data", () => null],
  ["Forward", ({ go }) => go(1), "/settings/sync", () => null],
];

describe.each(WAYS)("%s", (_, leave, to, focused) => {
  it("leaves at once without changes, also after one was taken back", async () => {
    const page = await open();
    await userEvent.click(covers());
    await userEvent.click(covers());
    await leave(page);
    await waitFor(() => {
      expect(page.address()).toBe(to);
    });
    expect(question()).toBeNull();
  });

  it("asks with a change; Stay leaves the address, the form and the focus as they were", async () => {
    const page = await open();
    await userEvent.click(covers());
    const key = page.router.state.location.key;
    for (const stay of [
      () => answer("Stay"),
      () => answer("Close"),
      () => fireEvent(dialog(), new Event("cancel", { cancelable: true })),
    ]) {
      await leave(page);
      await waitFor(() => {
        expect(question()).toBeVisible();
      });
      expect(within(dialog()).getByRole("button", { name: "Stay" })).toHaveFocus();
      expect(question()).toHaveAccessibleDescription("What you changed here isn't saved.");
      await stay();
      expect(question()).toBeNull();
      expect(page.router.state.location.key).toBe(key);
      expect(covers()).not.toBeChecked();
      expect(covers()).toHaveFocus();
    }
  });

  it("goes on with Discard, and coming back shows what is stored", async () => {
    const page = await open();
    await userEvent.click(covers());
    await leave(page);
    await waitFor(() => {
      expect(question()).toBeVisible();
    });
    await answer("Discard changes");
    await waitFor(() => {
      expect(page.address()).toBe(to);
    });
    expect(question()).toBeNull();
    if (focused()) expect(focused()).toHaveFocus();
    await page.go("/settings/cover-art");
    expect(covers()).toBeChecked();
  });
});

it("asks with the last place that somebody wanted to go to", async () => {
  const page = await open();
  await userEvent.click(covers());
  await page.go(1);
  expect(question()).toBeVisible();
  await page.go(-1); // the browser's own button works with the dialog open
  expect(question()).toBeVisible();
  await answer("Discard changes");
  await waitFor(() => {
    expect(page.address()).toBe("/settings/data");
  });
});

it("puts the focus back also when Back was pressed with the question open", async () => {
  const page = await open();
  await userEvent.click(covers());
  await userEvent.click(link("Home", "Main"));
  await page.go(-1);
  await answer("Stay");
  expect(covers()).toHaveFocus();
});

it("puts the focus back on a link that was opened with Enter, also after a drag", async () => {
  await open();
  await userEvent.click(covers());
  fireEvent.pointerDown(document.body); // and released elsewhere: no click
  link("Home", "Main").focus();
  await userEvent.keyboard("{Enter}");
  await answer("Stay");
  expect(link("Home", "Main")).toHaveFocus();
});

it("doesn't ask on the way to the same page", async () => {
  const page = await open();
  await userEvent.click(covers());
  await userEvent.click(link("Cover art"));
  await page.go("/settings/cover-art#x");
  expect(question()).toBeNull();
  expect(covers()).not.toBeChecked();
});

it("goes back to nothing when nothing had the focus", async () => {
  await open();
  await userEvent.click(covers());
  covers().blur();
  press("page.about");
  await waitFor(() => {
    expect(question()).toBeVisible();
  });
  await answer("Stay");
  expect(document.body).toHaveFocus();
});

describe("what the app does itself never asks", () => {
  const ended = async (page: Opened) => {
    act(() => {
      switchRole(page.client, { role: "guest" });
    });
    await waitFor(() => {
      expect(page.address()).toBe("/settings/sign-in");
    });
    expect(question()).toBeNull();
  };

  it("when the session has ended", async () => {
    const page = await open();
    await userEvent.click(covers());
    useSession("guest");
    await ended(page);
  });

  it("when it ends with the question open, which goes, and nothing asks later", async () => {
    const page = await open();
    await userEvent.click(covers());
    await userEvent.click(link("Home", "Main"));
    expect(question()).toBeVisible();
    useSession("guest");
    await ended(page);
    await userEvent.click(link("About", "Main"));
    await waitFor(() => {
      expect(page.address()).toBe("/about");
    });
    expect(question()).toBeNull();
  });

  it("when a redirect comes with the form still there", async () => {
    const page = await open();
    await userEvent.click(covers());
    await act(() => page.router.navigate("/about", { replace: true }));
    expect(page.address()).toBe("/about");
    expect(question()).toBeNull();
  });

  it("when a request is refused for it", async () => {
    server.use(http.put("/api/settings/cover-art", () => new HttpResponse(null, { status: 401 })));
    const page = await open();
    await userEvent.click(covers());
    useSession("guest");
    await userEvent.click(screen.getByRole("button", { name: "Save cover art" }));
    await waitFor(() => {
      expect(page.address()).toBe("/settings/sign-in");
    });
    expect(question()).toBeNull();
  });
});

// A form that has what the test says; undefined: the page has none.
describe("while the question is open", () => {
  function Form({ has }: { has: Unsaved }) {
    useUnsaved(has);
    return null;
  }
  let show: (has: Unsaved | undefined) => void;
  function Page() {
    const [has, setHas] = useState<Unsaved | undefined>("changed");
    show = (next) => {
      act(() => {
        setHas(next);
      });
    };
    return (
      <>
        <Link to="/about">Away</Link>
        {has && <Form has={has} />}
        <UnsavedGuard />
      </>
    );
  }
  async function asked() {
    const { router } = renderAt("/", <Page />);
    await userEvent.click(screen.getByRole("link", { name: "Away" }));
    expect(question()).toBeVisible();
    return () => router.state.location.pathname;
  }

  it("goes on if nothing is unsaved any more", async () => {
    const address = await asked();
    show("nothing");
    await waitFor(() => {
      expect(address()).toBe("/about");
    });
    expect(question()).toBeNull();
  });

  it("forgets the question if the form goes, also when it comes back", async () => {
    const address = await asked();
    show(undefined);
    expect(question()).toBeNull();
    show("changed");
    await act(() => Promise.resolve());
    expect(question()).toBeNull();
    expect(address()).toBe("/");
  });
});
