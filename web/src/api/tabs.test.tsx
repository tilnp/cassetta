import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";

import {
  useCharts,
  useHeatmap,
  useRewind,
  useRewindPeriods,
  useSession,
  useSettings,
  useSetup,
  useStreaks,
  useTotals,
  useViewer,
} from "../test/handlers";
import { renderAt, testQueryClient } from "../test/render";
import { server } from "../test/server";
import { ApiError } from "./errors";
import {
  endSessionOn401,
  sessionKey,
  useChangePassword,
  useFollowTabs,
  useLogin,
  useLogout,
  useSession as useCurrentSession,
} from "./session";

const chart = (name: string) =>
  http.get("/api/stats/top-artists", () =>
    HttpResponse.json({
      timeframe: { kind: "all-time", first: null, last: null },
      total: 1,
      artists: [{ rank: 1, id: 1, name, plays: 9, durationMs: 0 }],
    }),
  );

// What the server answers to every tab of the browser: they share the cookie. The viewer may use the same either way, so
// that it can't be the viewer's check that drops anything.
const useAdminAnswers = () => {
  useSession("admin");
  server.use(chart("Hidden artist"));
};
const useGuestAnswers = () => {
  useSession("guest");
  server.use(chart("Shown artist"));
};

const checkHangs = () => {
  server.use(http.get("/api/session", () => new Promise<never>(() => undefined)));
};

// otherTab is another tab of this browser: a query client of its own, which signs in and out.
function otherTab(role?: "admin" | "guest") {
  server.use(
    http.post("/api/session", () => {
      useAdminAnswers();
      return HttpResponse.json({ role: "admin" });
    }),
    http.delete("/api/session", () => {
      useGuestAnswers();
      return new HttpResponse(null, { status: 204 });
    }),
  );
  const client = testQueryClient();
  if (role) client.setQueryData(sessionKey, { role });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(
    () => {
      useFollowTabs();
      useCurrentSession(); // as the layout does
      return { login: useLogin(), logout: useLogout(), change: useChangePassword() };
    },
    { wrapper },
  );
  return {
    signIn: () => act(() => result.current.login.mutateAsync("a password long enough")),
    signOut: () => act(() => result.current.logout.mutateAsync()),
    changePassword: () =>
      act(() =>
        result.current.change
          .mutateAsync({
            currentPassword: "the current one",
            newPassword: "a new one, long enough",
          })
          .catch(() => undefined),
      ),
    check: () => act(() => client.refetchQueries({ queryKey: sessionKey })),
  };
}

// tell is a notice of a tab that isn't there, for an order of events that is hard to get otherwise.
const tell = (notice: string) => {
  const channel = new BroadcastChannel("cassetta-session");
  channel.postMessage(notice);
  channel.close();
};

beforeEach(() => {
  useSetup(true);
  useViewer();
  useTotals({ plays: 9 });
  useStreaks();
  useHeatmap();
  useCharts();
});

// No test here waits for a check: neither the minute passes nor does the tab become visible again.
describe("a sign-in or sign-out in another tab", () => {
  it("turns a guest's page to the admin's view and back", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const other = otherTab();

    await other.signIn();
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });

    await other.signOut();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  });

  // The role is a guest's all along, since the check gets no answer. What the page asked for in between is the admin's.
  it("drops what a guest's page got while the other was signed in", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const other = otherTab();
    server.use(
      http.post("/api/session", () => {
        useAdminAnswers();
        checkHangs();
        return HttpResponse.json({ role: "admin" });
      }),
    );

    await other.signIn();
    await act(() => client.refetchQueries({ queryKey: ["stats"] }));
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "the admin's"); // one that no view shows
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });

    await other.signOut();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
  });

  it("drops an answer that was still on its way at the sign-out", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const other = otherTab();
    let answer: (() => void) | undefined;
    server.use(
      http.get(
        "/api/stats/top-artists",
        () =>
          new Promise<Response>((resolve) => {
            answer = () => {
              resolve(
                HttpResponse.json({
                  timeframe: { kind: "all-time", first: null, last: null },
                  total: 1,
                  artists: [{ rank: 1, id: 1, name: "Hidden artist", plays: 9, durationMs: 0 }],
                }),
              );
            };
          }),
      ),
    );
    void client.refetchQueries({ queryKey: ["stats", "artists"] });
    await waitFor(() => {
      expect(answer).toBeDefined();
    });
    await other.signOut();
    await act(async () => {
      answer?.();
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
  });

  it("ends the admin's view at once, without the session's answer", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    const other = otherTab();

    checkHangs();
    server.use(
      http.delete("/api/session", () => {
        server.use(chart("Shown artist"));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await other.signOut();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  });

  it("doesn't undo a sign-out with a check asked for before it", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const other = otherTab("guest"); // it knows its role, so the one check below is this page's
    const answers: (() => void)[] = [];
    server.use(
      http.post("/api/session", () => {
        server.use(
          http.get(
            "/api/session",
            () =>
              new Promise<Response>((resolve) => {
                answers.push(() => {
                  resolve(HttpResponse.json({ role: "admin" }));
                });
              }),
          ),
        );
        return HttpResponse.json({ role: "admin" });
      }),
    );
    await other.signIn(); // this page asks for its session
    await waitFor(() => {
      expect(answers).toHaveLength(1);
    });
    client.setQueryData(["stats", "probe"], "the admin's");
    await other.signOut();
    await waitFor(() => {
      expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
    });
    client.setQueryData(["stats", "probe"], "the guest's");
    await act(async () => {
      for (const answer of answers) answer();
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
    expect(client.getQueryData(["stats", "probe"])).toBe("the guest's"); // nor drops its answers
  });

  it("leaves an admin's page and an unsaved choice alone when the other signs in", async () => {
    useAdminAnswers();
    useSettings();
    renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.click(heatmap());
    expect(heatmap()).not.toBeChecked();
    const other = otherTab();
    await other.signIn();
    await act(() => new Promise((r) => setTimeout(r, 50)));
    expect(heatmap()).not.toBeChecked();
  });
});

// The server ends a session by itself too (idle timeout, a password change). The tab whose check finds it tells the others.
describe("a session that has ended, noticed in another tab", () => {
  const otherFindsIt = () => otherTab("admin").check();

  it("turns an admin's page to the guest view", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    useGuestAnswers();
    await otherFindsIt();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  });

  it("leaves an admin's page alone when its session is still good", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "kept");
    let asked = 0;
    server.use(
      http.get("/api/session", () => {
        asked++;
        return HttpResponse.json({ role: "admin" });
      }),
    );
    tell("ended"); // of the session before
    await waitFor(() => {
      expect(asked).toBe(1);
    });
    await act(() => new Promise((r) => setTimeout(r, 50)));
    expect(client.getQueryData(["stats", "probe"])).toBe("kept");
    expect(screen.getByText("Hidden artist")).toBeInTheDocument();
  });

  it("empties a guest's page, whose answers may be from before", async () => {
    useGuestAnswers();
    server.use(chart("Hidden artist"));
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "the admin's");
    useGuestAnswers();
    await otherFindsIt();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
  });

  // A third tab has just signed in when the second one's notice, about the session before, arrives.
  it("doesn't keep a guest's page from a sign-in that came first", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const third = otherTab();
    server.use(
      http.post("/api/session", () => {
        useAdminAnswers();
        checkHangs();
        return HttpResponse.json({ role: "admin" });
      }),
    );
    await third.signIn();
    useAdminAnswers();
    tell("ended");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    await waitFor(() => {
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    });
  });
});

// Without BroadcastChannel (an old browser) a tab learns of it from its checks, as before.
it("works in a browser without BroadcastChannel", async () => {
  vi.stubGlobal("BroadcastChannel", undefined);
  try {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    const other = otherTab();
    await other.signIn();
    await other.signOut();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
    expect(screen.getByText("Shown artist")).toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});

// What the reviews found (2026-12-28).
// Another tab changes the password: from the server's commit until the browser has the new cookie, the old one is a guest's.
describe("a change of the password in another tab", () => {
  // The notice has arrived, and what follows from it is done.
  const told = (notice: string) =>
    act(async () => {
      tell(notice);
      await new Promise((r) => setTimeout(r, 50));
    });

  it("replaces what an admin's page was answered as a guest meanwhile", async () => {
    useAdminAnswers();
    const { client } = renderAt("/?timeframe=all-time");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    await told("renewing");
    useGuestAnswers();
    await act(() => client.refetchQueries({ queryKey: ["stats"] }));
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    useAdminAnswers();
    await told("renewed");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
  });

  it("keeps an admin's page and an unsaved choice, also when a check comes in between", async () => {
    useSession("admin");
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled();
    });
    await userEvent.click(heatmap());
    await told("renewing");
    useSession("guest");
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    expect(heatmap()).not.toBeChecked();
    useSession("admin");
    await told("renewed");
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    expect(heatmap()).not.toBeChecked();
  });

  // The other tab may be closed halfway, or its answer lost: the check counts again after a while, and at once after a sign-out.
  it("believes the end of the session again after a minute", async () => {
    useSession("admin");
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    await screen.findByRole("checkbox", { name: "Activity heatmap" });
    await told("renewing");
    useSession("guest");
    const now = Date.now();
    const clock = vi.spyOn(Date, "now").mockReturnValue(now + 61_000);
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    clock.mockRestore();
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
  });

  // A wrong current password, for example: nothing has changed, and the session may end like any other time.
  it("believes the end of the session at once after a change that failed", async () => {
    useSession("admin");
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    await screen.findByRole("checkbox", { name: "Activity heatmap" });
    const other = otherTab("admin");
    server.use(
      http.put("/api/settings/password", () => HttpResponse.json({ status: 400 }, { status: 400 })),
    );
    await other.changePassword();
    await act(() => new Promise((r) => setTimeout(r, 50)));
    useSession("guest");
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
  });

  // A tab opened meanwhile hasn't heard of the change, so it takes the guest's answer for the end of the session. Neither
  // may another tab's sign-in, whose session the change may end too, open the others to such an answer.
  it.each(["ended", "signed-in"])(
    "keeps an admin's page at the notice %s in between",
    async (notice) => {
      useSession("admin");
      useSettings();
      const { client } = renderAt("/settings/guest-access");
      await screen.findByRole("checkbox", { name: "Activity heatmap" });
      await told("renewing");
      useSession("guest");
      await told(notice);
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
      await act(() => client.refetchQueries({ queryKey: sessionKey }));
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
      useSession("admin");
      await told("renewed");
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    },
  );

  it("waits for a change that still runs when another tab's has failed", async () => {
    useSession("admin");
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    await screen.findByRole("checkbox", { name: "Activity heatmap" });
    await told("renewing");
    await told("renewing");
    await told("renewed");
    useSession("guest");
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    await told("renewed");
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
  });

  it("doesn't take a guest's answer to a first request that comes only after the change", async () => {
    useSession("admin");
    let answer: (() => void) | undefined;
    server.use(
      http.get(
        "/api/stats/top-artists",
        () =>
          new Promise<Response>((resolve) => {
            answer = () => {
              resolve(
                HttpResponse.json({
                  timeframe: { kind: "all-time", first: null, last: null },
                  total: 1,
                  artists: [{ rank: 1, id: 1, name: "Shown artist", plays: 9, durationMs: 0 }],
                }),
              );
            };
          }),
      ),
    );
    renderAt("/?timeframe=all-time");
    await told("renewing");
    await waitFor(() => {
      expect(answer).toBeDefined();
    });
    useAdminAnswers();
    await told("renewed");
    await act(async () => {
      answer?.();
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    expect(screen.queryByText("Shown artist")).toBeNull();
  });

  it("believes a sign-out at once", async () => {
    useSession("admin");
    useSettings();
    renderAt("/settings/guest-access");
    await screen.findByRole("checkbox", { name: "Activity heatmap" });
    await told("renewing");
    useSession("guest");
    await told("signed-out");
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
  });
});

describe("a notice in the less usual states", () => {
  const slowFirstCheck = () => {
    const answers: ((role: "admin" | "guest") => void)[] = [];
    server.use(
      http.get(
        "/api/session",
        () =>
          new Promise<Response>((resolve) => {
            answers.push((role) => {
              resolve(HttpResponse.json({ role }));
            });
          }),
      ),
    );
    return answers;
  };

  // A tab that is slow to say it may be overtaken by another one's sign-in.
  it("asks the server at a sign-out too, which may be older than a sign-in", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    let asked = 0;
    server.use(
      http.get("/api/session", () => {
        asked++;
        return HttpResponse.json({ role: "admin" });
      }),
    );
    tell("signed-out");
    await waitFor(() => {
      expect(asked).toBe(1);
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    });
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
  });

  // Nothing on this page but its cards reads the session, so removing the answers alone would leave them on the screen.
  // The notice replaces the check that the 401 asked for, so that one's outcome no longer decides anything.
  it("gives an admin's page up after a 401, also when a notice asks again and the server can't answer", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    let asked = 0;
    server.use(
      http.get("/api/session", () => {
        asked++;
        return asked === 1
          ? new Promise<never>(() => undefined)
          : HttpResponse.json({ status: 500 }, { status: 500 });
      }),
      chart("Shown artist"),
    );
    act(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    });
    await waitFor(() => {
      expect(asked).toBe(1);
    });
    tell("signed-in");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
  });

  it("empties an admin's Rewind at a sign-out", async () => {
    useAdminAnswers();
    useRewindPeriods();
    useRewind();
    const { client } = renderAt("/rewind/2025");
    await screen.findByRole("heading", { level: 1, name: "2025" });
    await waitFor(() => {
      expect(client.isFetching()).toBe(0);
    });
    const other = otherTab();
    let asked = 0;
    server.use(
      http.get("/api/rewind/2025", () => {
        asked++;
        return new Promise<never>(() => undefined);
      }),
    );
    await other.signOut();
    await waitFor(() => {
      expect(asked).toBe(1);
    });
    expect(screen.queryByRole("article")).toBeNull();
  });

  it("keeps a page that is still loading from believing in the end of an older session", async () => {
    const answers = slowFirstCheck();
    const { client } = renderAt("/import");
    await waitFor(() => {
      expect(answers).toHaveLength(1);
    });
    tell("ended");
    await waitFor(() => {
      expect(answers).toHaveLength(2);
    });
    expect(client.getQueryData(sessionKey)).toBeUndefined();
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  it("drops a guest's answers of a page that is still loading at a sign-in", async () => {
    const answers = slowFirstCheck();
    const { client } = renderAt("/");
    await waitFor(() => {
      expect(answers).toHaveLength(1);
    });
    client.setQueryData(["stats", "probe"], "the guest's");
    const other = otherTab();
    server.use(http.post("/api/session", () => HttpResponse.json({ role: "admin" })));
    await other.signIn();
    await waitFor(() => {
      expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
    });
  });

  it.each(["ended", "signed-in"])(
    "ignores a check asked for before the notice %s",
    async (notice) => {
      useAdminAnswers();
      const { client } = renderAt("/");
      expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
      client.setQueryData(["stats", "probe"], "the admin's");
      const answers = slowFirstCheck();
      void client.refetchQueries({ queryKey: sessionKey });
      await waitFor(() => {
        expect(answers).toHaveLength(1);
      });
      tell(notice);
      await waitFor(() => {
        expect(answers).toHaveLength(2);
      });
      await act(async () => {
        answers[0]?.("guest"); // about the older session
        await new Promise((r) => setTimeout(r, 50));
        answers[1]?.("admin");
        await new Promise((r) => setTimeout(r, 50));
      });
      expect(client.getQueryData(["stats", "probe"])).toBe("the admin's");
      expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
    },
  );

  // The check replaced by the notice's comes back with what was there before it: here an older check's error.
  it("keeps an admin's page when a notice replaces a 401's check, after one that had failed", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    server.use(http.get("/api/session", () => HttpResponse.json({ status: 500 }, { status: 500 })));
    await act(() => client.refetchQueries({ queryKey: sessionKey }));
    expect(client.getQueryState(sessionKey)?.status).toBe("error");
    const answers = slowFirstCheck();
    act(() => {
      endSessionOn401(client, new ApiError(401, undefined, undefined));
    });
    await waitFor(() => {
      expect(answers).toHaveLength(1);
    });
    tell("signed-in");
    await waitFor(() => {
      expect(answers).toHaveLength(2);
    });
    await act(async () => {
      answers[1]?.("admin");
      await new Promise((r) => setTimeout(r, 50));
    });
    expect(client.getQueryData(sessionKey)).toEqual({ role: "admin" });
  });

  it("doesn't tell the others of an end that two of them have told it of", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    const heard: unknown[] = [];
    const ear = new BroadcastChannel("cassetta-session");
    ear.onmessage = (e: MessageEvent<unknown>) => heard.push(e.data);
    try {
      const answers = slowFirstCheck();
      for (const n of [1, 2]) {
        tell("ended");
        await waitFor(() => {
          expect(answers).toHaveLength(n);
        });
      }
      await act(() => new Promise((r) => setTimeout(r, 50))); // the first check, replaced, has come to its end
      answers[1]?.("guest");
      await waitFor(() => {
        expect(client.getQueryData(sessionKey)).toEqual({ role: "guest" });
      });
      await act(() => new Promise((r) => setTimeout(r, 50)));
      expect(heard).toEqual(["ended", "ended"]);
    } finally {
      ear.close();
    }
  });

  // The overview answers a guest too, so there a check finds the end of the session, not a 401.
  it("is told of an end that another tab's check found, once", async () => {
    useGuestAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "the admin's");
    const heard: unknown[] = [];
    const ear = new BroadcastChannel("cassetta-session");
    ear.onmessage = (e: MessageEvent<unknown>) => heard.push(e.data);
    try {
      const other = otherTab("admin");
      await other.check();
      await waitFor(() => {
        expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
      });
      await act(() => new Promise((r) => setTimeout(r, 50)));
      expect(heard).toEqual(["ended"]);
    } finally {
      ear.close();
    }
  });
});

// Firefox has BroadcastChannel but refuses it where cookies and site data are blocked.
it("works in a browser that refuses BroadcastChannel", async () => {
  vi.stubGlobal(
    "BroadcastChannel",
    vi.fn(function () {
      throw new DOMException("The operation is insecure.", "SecurityError");
    }),
  );
  try {
    useGuestAnswers();
    renderAt("/");
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});
