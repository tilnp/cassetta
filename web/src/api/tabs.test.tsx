import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";

import {
  problem,
  useCharts,
  useHeatmap,
  useSession,
  useSettings,
  useSetup,
  useStreaks,
  useTotals,
  useViewer,
} from "../test/handlers";
import { renderAt, testQueryClient } from "../test/render";
import { server } from "../test/server";
import { sessionKey, useFollowTabs, useLogin, useLogout } from "./session";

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
function otherTab(role?: "admin") {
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
      return { login: useLogin(), logout: useLogout() };
    },
    { wrapper },
  );
  return {
    signIn: () => act(() => result.current.login.mutateAsync("a password long enough")),
    signOut: () => act(() => result.current.logout.mutateAsync()),
  };
}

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
    const other = otherTab();
    let answer: (() => void) | undefined;
    server.use(
      http.post("/api/session", () => {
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
        );
        return HttpResponse.json({ role: "admin" });
      }),
    );
    await other.signIn(); // this page asks for its session
    await waitFor(() => {
      expect(answer).toBeDefined();
    });
    await other.signOut();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    client.setQueryData(["stats", "probe"], "the guest's");
    await act(async () => {
      answer?.();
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

// A tab whose session the server has ended (idle timeout, a password change) learns it from a 401. That may be about a session
// a newer sign-in has replaced since, so the others ask the server instead of believing it.
describe("a session that has ended, noticed in another tab", () => {
  const otherGetsA401 = async () => {
    const other = otherTab("admin");
    server.use(http.delete("/api/session", () => problem(401)));
    await expect(other.signOut()).rejects.toThrow();
  };

  it("turns an admin's page to the guest view", async () => {
    useAdminAnswers();
    const { client } = renderAt("/");
    expect(await screen.findByText("Hidden artist")).toBeInTheDocument();
    useGuestAnswers();
    await otherGetsA401();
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
    await otherGetsA401();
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
    await otherGetsA401();
    expect(await screen.findByText("Shown artist")).toBeInTheDocument();
    expect(screen.queryByText("Hidden artist")).toBeNull();
    expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
  });

  // A third tab has just signed in when the second one's 401, about the session before, arrives.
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
    await otherGetsA401();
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
