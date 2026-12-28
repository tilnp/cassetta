import type { QueryClient } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import {
  problem,
  sessionEnded,
  useCharts,
  useHeatmap,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useStreaks,
  useSyncs,
  useTotals,
  useViewer,
  viewer,
} from "../test/handlers";
import { renderAt } from "../test/render";
import { ApiError } from "./errors";
import { endSessionOn401, sessionKey } from "./session";
import { viewerKey } from "./viewer";
import { server } from "../test/server";

// Review finding 1: a session that ended on the server (idle timeout, a password change, another tab's sign-out)
// must not leave the app believing it is the admin.
describe("a session that has ended on the server", () => {
  it("turns the app into the guest view on a 401, so the admin can sign in again", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(http.get("/api/settings", () => sessionEnded()));
    renderAt("/settings/account");
    // The Settings › Sign in tab, which comes back to the page (docs/design.md, Settings).
    const tab = await screen.findByRole("region", { name: "Sign in" });
    expect(within(tab).getByLabelText("Password")).toBeInTheDocument();
    expect(
      within(screen.getByRole("navigation", { name: "Settings sections" })).getByRole("link", {
        name: "Sign in",
      }),
    ).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("region", { name: "ListenBrainz account" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
  });

  it("drops the admin's cached answers with the role, the viewer's kinds among them", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(
      http.get("/api/settings", () => sessionEnded()),
      // Asked for again as the guest: that answer must not come before the check below.
      http.get("/api/viewer", () => new Promise<never>(() => undefined)),
    );
    const { client } = renderAt("/settings/timezone");
    client.setQueryData(viewerKey, viewer({ timeframes: ["day"] }));
    client.setQueryData(["stats", "artists", { timeframe: "all-time" }, 10, 0], {
      total: 1,
      rows: [],
    });
    await screen.findByRole("region", { name: "Sign in" });
    expect(client.getQueryData(viewerKey)).toBeUndefined();
    expect(
      client.getQueryData(["stats", "artists", { timeframe: "all-time" }, 10, 0]),
    ).toBeUndefined();
  });

  it("does the same on a mutation's 401", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(
      http.get("/api/settings", () => new Promise<never>(() => undefined)),
      http.delete("/api/session", () => sessionEnded()),
    );
    renderAt("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeInTheDocument();
  });
});

// A 401 may be about a session that a newer sign-in in another tab has replaced: the server is asked before the page goes.
describe("a 401 while the session is good", () => {
  it("keeps the admin's page and an unsaved choice", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.click(heatmap());
    await act(async () => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    expect(heatmap()).not.toBeChecked();
  });

  it("gives the page up when the server can't be asked", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    server.use(http.get("/api/session", () => problem(500)));
    act(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    });
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  });

  // Two requests are refused at once, after a background check that had failed. That check's error says nothing about the
  // session. The second 401 came during the first one's check, which may be older than it, so the server is asked once more.
  it("keeps the page when a check had failed before two 401s", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.click(heatmap());
    server.use(http.get("/api/session", () => problem(500)));
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    expect(client.getQueryState(sessionKey)?.status).toBe("error");
    let checks = 0;
    server.use(
      http.get("/api/session", async () => {
        checks++;
        await new Promise((r) => setTimeout(r, 100));
        return HttpResponse.json({ role: "admin" });
      }),
    );
    await act(async () => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
      await waitFor(() => {
        expect(checks).toBe(1);
      });
      endSessionOn401(client, new ApiError(401, undefined, undefined));
      await new Promise((r) => setTimeout(r, 200));
    });
    await act(() => new Promise((r) => setTimeout(r, 200)));
    expect(checks).toBe(2);
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    expect(heatmap()).not.toBeChecked();
  });

  // A proxy in front with a sign-in of its own answers so; Cassetta never does.
  it("gives the page up when the check itself is refused, without asking for ever", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    let checks = 0;
    server.use(
      http.get("/api/session", () => {
        checks++;
        return problem(401);
      }),
    );
    void client.refetchQueries({ queryKey: sessionKey });
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    await act(() => new Promise((r) => setTimeout(r, 100)));
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
    expect(checks).toBe(2);
  });

  // A page that asks every second is refused again before a slow check is answered.
  it("gives the page up although 401s come faster than the check's answer", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    server.use(
      http.get("/api/session", async () => {
        await new Promise((r) => setTimeout(r, 150));
        return HttpResponse.json({ role: "guest" });
      }),
    );
    const refusals = setInterval(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    }, 50);
    try {
      expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    } finally {
      clearInterval(refusals);
    }
  });

  // A save is refused while the answer to an older check is still on its way.
  it("gives the page up when the session ends during a check that found it good", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    const roles = ["admin", "guest"];
    let checks = 0;
    server.use(
      http.get("/api/session", async () => {
        const role = roles[checks++] ?? "guest";
        await new Promise((r) => setTimeout(r, 100));
        return HttpResponse.json({ role });
      }),
    );
    act(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    });
    await waitFor(() => {
      expect(checks).toBe(1);
    });
    act(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    });
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    expect(checks).toBe(2);
  });

  it("gives the page up when the check never gets an answer", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    let checks = 0;
    server.use(
      http.get("/api/session", () => {
        checks++;
        return new Promise<never>(() => undefined);
      }),
    );
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      act(() => {
        endSessionOn401(client, new ApiError(401, undefined, undefined));
      });
      await waitFor(() => {
        expect(checks).toBe(1);
      });
      await act(() => vi.advanceTimersByTimeAsync(14_000));
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
      await act(() => vi.advanceTimersByTimeAsync(2_000));
      expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
      expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("asks again for what was refused, once", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    let asked = 0;
    let refuse = 1;
    server.use(
      http.get("/api/settings", () => {
        asked++;
        return asked <= refuse ? problem(401) : undefined; // else the handler before answers
      }),
    );
    const { client, unmount } = renderAt("/settings/guest-access");
    await waitFor(() => {
      expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toBeEnabled();
    });
    expect(asked).toBe(2);

    // Once for every answer: it has had one since, although a restore, say, has reset it.
    asked = 0;
    await act(() => client.resetQueries({ queryKey: ["settings"] }));
    await waitFor(() => {
      expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toBeEnabled();
    });
    expect(asked).toBe(2);
    unmount();

    // A server that goes on refusing isn't asked for ever.
    asked = 0;
    refuse = Infinity;
    renderAt("/settings/guest-access");
    await waitFor(() => {
      expect(asked).toBe(2);
    });
    await act(() => new Promise((r) => setTimeout(r, 100)));
    expect(asked).toBe(2);
  });
});

// The session is asked for again in the background: a check that fails says nothing about the session, so it must not
// replace the page, nor what was typed into it.
describe("a session check that fails", () => {
  const failCheck = async (client: QueryClient) => {
    server.use(http.get("/api/session", () => problem(500)));
    await act(async () => {
      await client.refetchQueries({ queryKey: sessionKey });
      await new Promise((r) => setTimeout(r, 0)); // the query cache tells the page in a timer
    });
    expect(client.getQueryState(sessionKey)?.status).toBe("error");
  };

  it("keeps an admin page and what was typed", async () => {
    useSession("admin");
    useSetup(false);
    useRestore();
    const { client } = renderAt("/setup");
    await userEvent.type(await screen.findByLabelText("ListenBrainz username"), "listener");
    await failCheck(client);
    expect(screen.getByLabelText("ListenBrainz username")).toHaveValue("listener");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps a settings page and an unsaved choice", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.click(heatmap());
    expect(heatmap()).not.toBeChecked();
    await failCheck(client);
    expect(heatmap()).not.toBeChecked();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each(["/setup", "/settings/account"])(
    "is an error at %s when it is the first",
    async (path) => {
      server.use(http.get("/api/session", () => problem(500)));
      renderAt(path);
      expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
    },
  );
});

// The overview's endpoints answer a guest too, so no 401 tells the open page that the session has ended.
describe("the overview after the session has ended", () => {
  const chart = (name: string) =>
    http.get("/api/stats/top-artists", () =>
      HttpResponse.json({
        timeframe: { kind: "all-time", first: null, last: null },
        total: 1,
        artists: [{ rank: 1, id: 1, name, plays: 9, durationMs: 0 }],
      }),
    );

  const useAdminAnswers = () => {
    useSession("admin");
    useSetup(true);
    useTotals({ plays: 9 });
    useStreaks();
    useHeatmap();
    useCharts();
    server.use(chart("Hidden artist"));
  };

  const useGuestAnswers = () => {
    useSession("guest");
    useViewer({ timeframes: ["all-time"], heatmap: false, topListLimit: 10 });
    server.use(chart("Shown artist"));
  };

  const openAsAdmin = async () => {
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    return client;
  };

  const expectGuestView = async (client: QueryClient) => {
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  };

  it("turns to the guest view within a minute", async () => {
    useAdminAnswers();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const client = await openAsAdmin();
      useGuestAnswers();
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      await expectGuestView(client);
    } finally {
      vi.useRealTimers();
    }
  });

  it("turns to the guest view when the window regains focus", async () => {
    useAdminAnswers();
    const client = await openAsAdmin();
    useGuestAnswers();
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    await expectGuestView(client);
  });

  // The page showed the admin's answers without knowing the role: the first check failed, the others went through.
  it("asks again within a minute after a failed first check", async () => {
    useAdminAnswers();
    server.use(http.get("/api/session", () => problem(500)));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const client = await openAsAdmin();
      expect(client.getQueryData(sessionKey)).toBeUndefined();
      useGuestAnswers();
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      await expectGuestView(client);
    } finally {
      vi.useRealTimers();
    }
  });

  it("drops what was asked for before the first answer, when a check had failed", async () => {
    useAdminAnswers();
    server.use(http.get("/api/session", () => problem(500)));
    const client = await openAsAdmin();
    // The viewer, asked for at the same moment, drops the statistics by itself; only the session's answer drops the rest.
    client.setQueryData(["probe"], "the admin's");
    useGuestAnswers();
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    await expectGuestView(client);
    expect(client.getQueryData(["probe"])).toBeUndefined();
  });

  // Another tab of the same browser signed in and out: this page's role was a guest's all along, but what it asked for in
  // between came with the admin's cookie. The viewer's answer, asked for every minute, shows it.
  it("drops what a guest's page got while another tab was signed in", async () => {
    useAdminAnswers();
    useSession("guest");
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const client = await openAsAdmin(); // a guest's page, answered as the admin
      client.setQueryData(["stats", "probe"], "the admin's");
      useGuestAnswers();
      // The default timeframe is among the guest's too, so the page itself has no reason to ask again.
      useViewer({ timeframes: ["last-30-days", "all-time"], topListLimit: 10 });
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      await expectGuestView(client);
      expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps the statistics when only the day has changed", async () => {
    useAdminAnswers();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const client = await openAsAdmin();
      client.setQueryData(["stats", "probe"], "kept");
      useViewer({ today: "2026-12-14" });
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      expect(client.getQueryData<{ today: string }>(viewerKey)?.today).toBe("2026-12-14");
      expect(client.getQueryData(["stats", "probe"])).toBe("kept");
    } finally {
      vi.useRealTimers();
    }
  });

  it("doesn't ask a guest's page for its session again", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      let asked = 0;
      useTotals();
      useStreaks();
      useHeatmap();
      server.use(
        http.get("/api/session", () => {
          asked++;
          return HttpResponse.json({ role: "guest" });
        }),
      );
      renderAt("/");
      expect(await screen.findByText("No listens yet")).toBeInTheDocument();
      await act(() => vi.advanceTimersByTimeAsync(180_000));
      act(() => {
        window.dispatchEvent(new Event("visibilitychange"));
      });
      await act(() => vi.advanceTimersByTimeAsync(100));
      expect(asked).toBe(1);
    } finally {
      vi.useRealTimers();
    }
  });
});

// A page that shows the failed first check keeps it, and its Try again: a check in the background would replace it.
it.each(["/setup", "/settings/account"])(
  "keeps the error at %s until it is retried",
  async (path) => {
    server.use(http.get("/api/session", () => problem(500)));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      renderAt(path);
      const alert = await screen.findByRole("alert");
      server.use(http.get("/api/session", () => new Promise<never>(() => undefined)));
      await act(() => vi.advanceTimersByTimeAsync(60_000));
      act(() => {
        window.dispatchEvent(new Event("visibilitychange"));
      });
      await act(() => vi.advanceTimersByTimeAsync(100));
      expect(alert).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  },
);

it("doesn't send the admin's requests as a guest's when a check finds the end", async () => {
  useSession("admin");
  useSetup(true);
  let asked = 0;
  useSettings();
  server.events.on("request:start", ({ request }) => {
    if (new URL(request.url).pathname === "/api/settings") asked++;
  });
  try {
    const { client } = renderAt("/settings/guest-access");
    await waitFor(() => {
      expect(screen.getByRole("checkbox", { name: "Activity heatmap" })).toBeEnabled();
    });
    const before = asked;
    useSession("guest");
    // Not in act, which would hold the page's rendering back until the refetch has been sent.
    void client.refetchQueries({ queryKey: sessionKey });
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    await act(() => new Promise((r) => setTimeout(r, 50)));
    expect(asked).toBe(before);
  } finally {
    server.events.removeAllListeners();
  }
});

// A check still running when the role changes was answered for the old role.
describe("a session check answered late", () => {
  it("doesn't undo a sign-out", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    let answer: (() => void) | undefined;
    server.use(
      http.get(
        "/api/session",
        () =>
          new Promise<Response>((resolve) => {
            answer = () => {
              resolve(HttpResponse.json({ role: "admin" }));
            };
          }),
      ),
      http.delete("/api/session", () => new HttpResponse(null, { status: 204 })),
    );
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => {
      expect(answer).toBeDefined();
    });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    await act(async () => {
      answer?.();
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
    expect(screen.getByRole("region", { name: "Sign in" })).toBeInTheDocument();
  });

  it("doesn't undo a sign-in", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/account");
    await screen.findByRole("region", { name: "Account" });
    let answer: (() => void) | undefined;
    server.use(
      http.get(
        "/api/session",
        () =>
          new Promise<Response>((resolve) => {
            answer = () => {
              resolve(HttpResponse.json({ role: "guest" }));
            };
          }),
      ),
      http.delete("/api/session", () => problem(401)), // the session has ended
      http.post("/api/session", () => HttpResponse.json({ role: "admin" })),
    );
    act(() => {
      window.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => {
      expect(answer).toBeDefined();
    });
    await userEvent.click(screen.getByRole("button", { name: "Sign out" }));
    await userEvent.type(await screen.findByLabelText("Password"), "correct horse battery");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("region", { name: "Account" })).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "the new session's");
    await act(async () => {
      answer?.();
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    expect(client.getQueryData(["stats", "probe"])).toBe("the new session's"); // nor drops its answers
    expect(screen.getByRole("region", { name: "Account" })).toBeInTheDocument();
  });
});
