import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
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
import { askFirst } from "./ask";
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
    () => userEvent.click(link("About", "Main")),
    "/about",
    () => link("About", "Main"),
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
  await userEvent.click(link("About", "Main"));
  await page.go(-1);
  await answer("Stay");
  expect(covers()).toHaveFocus();
});

it("puts the focus back on a link that was opened with Enter, also after a drag", async () => {
  await open();
  await userEvent.click(covers());
  fireEvent.pointerDown(document.body); // and released elsewhere: no click
  link("About", "Main").focus();
  await userEvent.keyboard("{Enter}");
  await answer("Stay");
  expect(link("About", "Main")).toHaveFocus();
});

it("doesn't ask on the way to the same page, however its address is written", async () => {
  const page = await open();
  for (const address of ["/settings/cover-art/", "/Settings/cover-art", "/settings/cover-art"]) {
    await page.go(address);
    await waitFor(() => {
      expect(covers()).toBeEnabled();
    });
    await userEvent.click(covers());
    await userEvent.click(link("Cover art"));
    expect(question()).toBeNull();
    expect(covers()).not.toBeChecked();
    await userEvent.click(covers());
  }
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

// closing says whether the browser would ask before it closes or loads the page again.
const closing = () => !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));

describe("closing the tab", () => {
  it("asks only while something is unsaved", async () => {
    await open();
    expect(closing()).toBe(false);
    await userEvent.click(covers());
    expect(closing()).toBe(true);
    await userEvent.click(covers());
    expect(closing()).toBe(false);
  });

  it("asks no more once the page is left, or the changes are saved", async () => {
    const page = await open();
    await userEvent.click(covers());
    await userEvent.click(link("About", "Main"));
    expect(closing()).toBe(true);
    await answer("Discard changes");
    expect(closing()).toBe(false);

    await page.go("/settings/cover-art");
    await userEvent.click(covers());
    server.use(http.put("/api/settings/cover-art", () => HttpResponse.json({ enabled: false })));
    await userEvent.click(screen.getByRole("button", { name: "Save cover art" }));
    await screen.findByText("Cover art saved.");
    expect(closing()).toBe(false);
  });

  // A listener alone can keep a browser from storing the page for Back.
  it("listens only while something is unsaved", async () => {
    const listens = vi.spyOn(window, "addEventListener");
    const of = () => listens.mock.calls.filter(([type]) => type === "beforeunload").length;
    await open();
    expect(of()).toBe(0);
    await userEvent.click(covers());
    expect(of()).toBe(1);
    listens.mockRestore();
  });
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
    await userEvent.click(link("About", "Main"));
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

  it.each(["changed", "saving", "changed-since"] as const)(
    "closing the tab asks: %s",
    async (has) => {
      renderAt("/", <Page />);
      show(has);
      await act(() => Promise.resolve());
      expect(closing()).toBe(true);
      show(undefined);
      expect(closing()).toBe(false);
    },
  );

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

// Owner, 2026-12-31: a save that ends within 300 ms shows nothing.
describe("during a save", () => {
  let show: (has: Unsaved | undefined) => void;
  function Form({ has }: { has: Unsaved }) {
    useUnsaved(has);
    return null;
  }
  function Page() {
    const [has, setHas] = useState<Unsaved | undefined>("saving");
    show = (next) => {
      act(() => {
        setHas(next);
      });
    };
    return (
      <>
        <Link to="/about">Away</Link>
        <Link to="/rewind">Further</Link>
        {has && <Form has={has} />}
        <UnsavedGuard />
      </>
    );
  }
  const after = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
  const press = (name: string) => {
    fireEvent.click(screen.getByRole("button", { name }));
  };
  const text = () => screen.queryByRole("dialog")?.querySelector("p")?.textContent;
  async function leave(to = "Away") {
    fireEvent.click(screen.getByRole("link", { name: to }));
    await after(0);
  }
  async function start() {
    const { router } = renderAt("/", <Page />);
    await leave();
    return () => router.state.location.pathname;
  }
  const SAVING =
    "Your changes are still being saved. If you leave now, you won't see whether that worked.";
  const FAILED = "Saving didn't work. Your changes aren't saved.";

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("goes on without a dialog if it is saved within 300 ms", async () => {
    const address = await start();
    await after(299);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(address()).toBe("/");
    show("nothing");
    await after(0);
    expect(address()).toBe("/about");
    await after(1000);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks at once if it fails within 300 ms, and says so", async () => {
    const address = await start();
    await after(100);
    show("changed");
    expect(question()).toBeVisible();
    expect(text()).toBe(FAILED);
    press("Discard changes");
    await after(0);
    expect(address()).toBe("/about");
  });

  it("says after 300 ms that it still runs, and goes on by itself once it is saved", async () => {
    const address = await start();
    await after(300);
    expect(screen.getByRole("dialog", { name: "Leave before it is saved?" })).toBeVisible();
    expect(text()).toBe(SAVING);
    expect(screen.queryByRole("button", { name: "Discard changes" })).toBeNull();
    expect(screen.getByRole("button", { name: "Stay" })).toHaveFocus();
    show("nothing");
    await after(0);
    expect(address()).toBe("/about");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("stays open if it fails then, says so, and keeps the focus", async () => {
    const address = await start();
    await after(300);
    show("changed");
    expect(question()).toBeVisible();
    expect(text()).toBe(FAILED);
    expect(screen.getByRole("button", { name: "Stay" })).toHaveFocus();
    press("Discard changes");
    await after(0);
    expect(address()).toBe("/about");
  });

  it("leaves with Leave anyway", async () => {
    const address = await start();
    await after(300);
    press("Leave anyway");
    await after(0);
    expect(address()).toBe("/about");
  });

  // The router tells the page of an answer only a moment later: until then the question still looks open, and React Router throws at a second answer.
  describe("in the moment after an answer", () => {
    const at = (name: string) => screen.getByRole("button", { name });

    it("doesn't leave twice when the save ends right after Leave anyway", async () => {
      const address = await start();
      await after(300);
      await act(async () => {
        at("Leave anyway").click();
        await Promise.resolve();
        show("nothing");
      });
      await after(0);
      expect(address()).toBe("/about");
      expect(screen.queryByText("Something went wrong")).toBeNull();
    });

    it("doesn't leave twice after a double click", async () => {
      const thrown = vi.fn((e: ErrorEvent) => {
        e.preventDefault();
      });
      window.addEventListener("error", thrown);
      const address = await start();
      show("changed");
      const discard = at("Discard changes");
      act(() => {
        discard.click();
        discard.click();
      });
      await after(0);
      window.removeEventListener("error", thrown);
      expect(address()).toBe("/about");
      expect(thrown).not.toHaveBeenCalled();
    });

    it("stays when the save ends right after Stay", async () => {
      const address = await start();
      await after(300);
      await act(async () => {
        at("Stay").click();
        await Promise.resolve();
        show("nothing");
      });
      await after(1000);
      expect(address()).toBe("/");
      expect(screen.queryByText("Something went wrong")).toBeNull();
    });
  });

  it("goes nowhere after Stay, whatever becomes of the save", async () => {
    const address = await start();
    await after(300);
    press("Stay");
    await after(0);
    show("nothing");
    await after(1000);
    expect(address()).toBe("/");
  });

  it("waits again and says nothing of an old failure at the next attempt", async () => {
    await start();
    await after(100);
    show("changed");
    press("Stay");
    await after(0);
    await leave();
    expect(text()).toBe("What you changed here isn't saved.");
    press("Stay");
    await after(0);
    show("saving");
    await leave();
    await after(299);
    expect(screen.queryByRole("dialog")).toBeNull();
    await after(1);
    expect(text()).toBe(SAVING);
  });

  it("waits as long for a later save after a slow one", async () => {
    await start();
    await after(300);
    press("Stay");
    await after(0);
    show("nothing");
    show("saving");
    await leave();
    await after(299);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("goes to the last place chosen while it waits, without waiting longer", async () => {
    const address = await start();
    await after(200);
    await leave("Further");
    await after(100);
    expect(text()).toBe(SAVING);
    show("nothing");
    await after(0);
    expect(address()).toBe("/rewind");
  });

  it("forgets it if the form goes while it waits", async () => {
    const address = await start();
    show(undefined);
    await after(1000);
    expect(address()).toBe("/");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  // Discarding doesn't claim the save, which goes on.
  it("asks at once if something was changed again, and speaks only of that", async () => {
    const address = await start();
    await after(100);
    show("changed-since");
    expect(question()).toBeVisible();
    expect(text()).toBe("Your save is on its way. What you changed since then isn't saved.");
    show("changed"); // saved, but not the later change
    expect(text()).toBe("What you changed here isn't saved.");
    press("Discard changes");
    await after(0);
    expect(address()).toBe("/about");
  });
});

describe("during a save of a real form", () => {
  let end: (answer: Response) => void;
  const saving = async () => {
    const answer = new Promise<Response>((r) => {
      end = r;
    });
    server.use(
      http.put("/api/settings/cover-art", async () => {
        const answered = await answer;
        if (answered.ok) useSettings({ coverArt: { enabled: false } });
        return answered;
      }),
    );
    const page = await open();
    await userEvent.click(covers());
    await userEvent.click(screen.getByRole("button", { name: "Save cover art" }));
    return page;
  };
  const stored = () => Response.json({ enabled: false });

  it("goes on by itself, and what is stored is on the page again", async () => {
    const page = await saving();
    await userEvent.click(link("About", "Main"));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(await screen.findByRole("dialog", { name: "Leave before it is saved?" })).toBeVisible();
    end(stored());
    await waitFor(() => {
      expect(page.address()).toBe("/about");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    await page.go("/settings/cover-art");
    expect(covers()).not.toBeChecked();
  });

  it("never opens a dialog if it is quick", async () => {
    const opened = vi.spyOn(HTMLDialogElement.prototype, "showModal");
    const page = await saving();
    await userEvent.click(link("About", "Main"));
    end(stored());
    await waitFor(() => {
      expect(page.address()).toBe("/about");
    });
    expect(opened).not.toHaveBeenCalled();
    opened.mockRestore();
  });

  it("says at once that it failed, with the form as it was", async () => {
    const page = await saving();
    await userEvent.click(link("About", "Main"));
    end(new Response(null, { status: 503 }));
    await waitFor(() => {
      expect(question()).toHaveAccessibleDescription(
        "Saving didn't work. Your changes aren't saved.",
      );
    });
    await answer("Stay");
    expect(page.address()).toBe("/settings/cover-art");
    expect(covers()).not.toBeChecked();
    expect(screen.getByRole("alert")).toBeVisible();
  });

  it("asks normally about a change made since", async () => {
    await saving();
    await userEvent.click(covers());
    await userEvent.click(covers());
    await userEvent.click(covers()); // back to what is stored until the save ends
    await userEvent.click(link("About", "Main"));
    expect(question()).toHaveAccessibleDescription(
      "Your save is on its way. What you changed since then isn't saved.",
    );
    end(stored());
    await waitFor(() => {
      expect(question()).toHaveAccessibleDescription("What you changed here isn't saved.");
    });
  });
});

// What is no navigation asks through askFirst: signing out, and closing the theme editor.
describe("askFirst", () => {
  let show: (has: Unsaved | undefined) => void;
  let done: ReturnType<typeof vi.fn<() => void>>;
  function Form({ has }: { has: Unsaved }) {
    useUnsaved(has);
    return <input aria-label="Field" />;
  }
  function Page({ first }: { first: Unsaved }) {
    const [has, setHas] = useState<Unsaved | undefined>(first);
    show = (next) => {
      act(() => {
        setHas(next);
      });
    };
    return (
      <>
        <Link to="/about">Away</Link>
        <button
          onClick={() => {
            askFirst(done);
          }}
        >
          Do it
        </button>
        {has && <Form has={has} />}
        <UnsavedGuard />
      </>
    );
  }
  async function doIt(first: Unsaved) {
    done = vi.fn<() => void>();
    const { router } = renderAt("/", <Page first={first} />);
    await userEvent.click(screen.getByRole("textbox", { name: "Field" }));
    await userEvent.click(screen.getByRole("button", { name: "Do it" }));
    return router;
  }

  it("does it at once when nothing is unsaved", async () => {
    await doIt("nothing");
    expect(done).toHaveBeenCalledOnce();
    expect(question()).toBeNull();
  });

  it("does nothing after Stay, with the focus back in the field", async () => {
    await doIt("changed");
    expect(done).not.toHaveBeenCalled();
    await answer("Stay");
    expect(done).not.toHaveBeenCalled();
    expect(question()).toBeNull();
    expect(screen.getByRole("textbox", { name: "Field" })).toHaveFocus();
    show("nothing");
    expect(done).not.toHaveBeenCalled();
  });

  it("does it once after Discard", async () => {
    await doIt("changed");
    await answer("Discard changes");
    expect(done).toHaveBeenCalledOnce();
    expect(question()).toBeNull();
    expect(screen.getByRole("button", { name: "Do it" })).toHaveFocus();
    show("nothing");
    expect(done).toHaveBeenCalledOnce();
  });

  // A press that no click ends: the right button's menu, a scroll by touch, a selection let go outside the window.
  it("puts the focus back where it was, not where it was before an earlier press", async () => {
    done = vi.fn<() => void>();
    renderAt("/", <Page first="changed" />);
    screen.getByRole("link", { name: "Away" }).focus();
    fireEvent.pointerDown(screen.getByRole("textbox", { name: "Field" }), { button: 2 });
    screen.getByRole("textbox", { name: "Field" }).focus();
    act(() => {
      askFirst(done); // by Esc
    });
    await answer("Stay");
    expect(screen.getByRole("textbox", { name: "Field" })).toHaveFocus();
  });

  it("waits for a save, and does it once that has ended", async () => {
    await doIt("saving");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(done).not.toHaveBeenCalled();
    show("nothing");
    expect(done).toHaveBeenCalledOnce();
  });

  it("forgets it if the form goes", async () => {
    await doIt("changed");
    show(undefined);
    expect(question()).toBeNull();
    show("changed");
    expect(question()).toBeNull();
    show("nothing");
    expect(done).not.toHaveBeenCalled();
  });

  // As a restore does it: the settings are read again, and the form's skeleton takes its place.
  it("forgets it if another form takes the place of the one it is about", async () => {
    done = vi.fn<() => void>();
    let swap: () => void = () => undefined;
    function Swapped() {
      const [form, setForm] = useState<"old" | "new">("old");
      swap = () => {
        act(() => {
          setForm("new");
        });
      };
      return (
        <>
          <Link to="/about">Away</Link>
          <Form key={form} has={form === "old" ? "changed" : "nothing"} />
          <UnsavedGuard />
        </>
      );
    }
    const { router } = renderAt("/", <Swapped />);
    await userEvent.click(screen.getByRole("link", { name: "Away" }));
    expect(question()).toBeVisible();
    swap();
    await act(() => Promise.resolve());
    expect(question()).toBeNull();
    expect(router.state.location.pathname).toBe("/");
  });

  it("goes where Back leads if that was pressed with the question open", async () => {
    const router = await doIt("changed");
    await act(() => router.navigate("/about"));
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    await answer("Discard changes");
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/about");
    });
    expect(done).not.toHaveBeenCalled();
  });

  it("forgets both after Stay", async () => {
    const router = await doIt("changed");
    await act(() => router.navigate("/about"));
    await answer("Stay");
    await act(() => Promise.resolve());
    expect(question()).toBeNull();
    expect(router.state.location.pathname).toBe("/");
    expect(done).not.toHaveBeenCalled();
    expect(screen.getByRole("textbox", { name: "Field" })).toHaveFocus();
  });

  it("does only the last of two things while a save runs", async () => {
    let router = await doIt("saving");
    await userEvent.click(screen.getByRole("link", { name: "Away" }));
    show("nothing");
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/about");
    });
    expect(done).not.toHaveBeenCalled();
    cleanup();

    done = vi.fn<() => void>();
    ({ router } = renderAt("/", <Page first="saving" />));
    await userEvent.click(screen.getByRole("link", { name: "Away" }));
    await userEvent.click(screen.getByRole("button", { name: "Do it" }));
    show("nothing");
    await act(() => Promise.resolve());
    expect(done).toHaveBeenCalledOnce();
    expect(router.state.location.pathname).toBe("/");
  });
});
