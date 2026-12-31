import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";

import type { Schemas } from "./client";
import { sessionKey, switchRole } from "./session";
import { shortcutsKey, useShortcutsOn, useSwitchShortcuts } from "./shortcuts";
import { KEY, readAgain } from "../shortcuts/here";
import { problem, sessionEnded, useStoredShortcuts } from "../test/handlers";
import { showTab, resetTab, testQueryClient } from "../test/render";
import { server } from "../test/server";

type Role = Schemas["Session"]["role"];

function on(role?: Role, client: QueryClient = testQueryClient()) {
  if (role) client.setQueryData(sessionKey, { role });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const useBoth = () => ({ on: useShortcutsOn(), change: useSwitchShortcuts() });
  return { client, ...renderHook(useBoth, { wrapper }) };
}

afterEach(() => {
  resetTab();
  localStorage.clear();
  readAgain();
});

describe("whether the keyboard shortcuts are on", () => {
  it("isn't known until the session is, and nothing is asked for", async () => {
    const { requests } = useStoredShortcuts();
    const { result, client } = on();
    expect(result.current.on).toBeUndefined();
    act(() => {
      switchRole(client, { role: "guest" });
    });
    await waitFor(() => {
      expect(result.current.on).toBe(true);
    });
    expect(requests).toEqual([]); // nor for a guest
  });

  it.each([true, false])(
    "is the server's %s for the admin, whatever the browser has",
    async (is) => {
      localStorage.setItem(KEY, is ? "off" : "on");
      readAgain();
      useStoredShortcuts(is);
      const { result } = on("admin");
      expect(result.current.on).toBeUndefined();
      await waitFor(() => {
        expect(result.current.on).toBe(is);
      });
      expect(localStorage.getItem(KEY)).toBe(is ? "off" : "on"); // the admin's isn't kept here
    },
  );

  it("isn't known while the server fails, and is once it answers", async () => {
    server.use(http.get("/api/settings/keyboard-shortcuts", () => problem(500)));
    const { result, client } = on("admin");
    await waitFor(() => {
      expect(client.getQueryState(shortcutsKey)?.status).toBe("error");
    });
    expect(result.current.on).toBeUndefined();
    useStoredShortcuts(false);
    showTab(false);
    showTab(true); // asked again when the tab is shown
    await waitFor(() => {
      expect(result.current.on).toBe(false);
    });
  });

  it("stays as it was when asking again fails", async () => {
    useStoredShortcuts(false);
    const { result, client } = on("admin");
    await waitFor(() => {
      expect(result.current.on).toBe(false);
    });
    server.use(http.get("/api/settings/keyboard-shortcuts", () => problem(500)));
    await act(() => client.refetchQueries({ queryKey: shortcutsKey }));
    expect(result.current.on).toBe(false);
  });

  it("is each one's own after a sign-in and a sign-out", async () => {
    useStoredShortcuts(false);
    const { result, client } = on("guest");
    expect(result.current.on).toBe(true);
    act(() => {
      switchRole(client, { role: "admin" });
    });
    await waitFor(() => {
      expect(result.current.on).toBe(false);
    });
    act(() => {
      switchRole(client, { role: "guest" });
    });
    await waitFor(() => {
      expect(result.current.on).toBe(true);
    });
    expect(client.getQueryData(shortcutsKey)).toBeUndefined(); // nothing of the admin's is left
  });

  it("changes with a save, for the page at once", async () => {
    const { stored } = useStoredShortcuts(true);
    const { result } = on("admin");
    await waitFor(() => {
      expect(result.current.on).toBe(true);
    });
    await act(() => result.current.change.mutateAsync(false));
    expect(result.current.on).toBe(false);
    expect(stored.enabled).toBe(false);
  });

  it("stays as it was when a save fails", async () => {
    useStoredShortcuts(true);
    const { result } = on("admin");
    await waitFor(() => {
      expect(result.current.on).toBe(true);
    });
    server.use(http.put("/api/settings/keyboard-shortcuts", () => problem(503)));
    await act(() => result.current.change.mutateAsync(false).catch(() => undefined));
    expect(result.current.on).toBe(true);
  });

  it("is the guest's once a save finds the session ended", async () => {
    useStoredShortcuts(false);
    const { result, client } = on("admin");
    await waitFor(() => {
      expect(result.current.on).toBe(false);
    });
    server.use(
      http.put("/api/settings/keyboard-shortcuts", () => sessionEnded()),
      http.get("/api/session", () => HttpResponse.json({ role: "guest" })),
    );
    await act(() => result.current.change.mutateAsync(true).catch(() => undefined));
    act(() => {
      switchRole(client, { role: "guest" }); // as the layout, which asks for the session, does
    });
    await waitFor(() => {
      expect(result.current.on).toBe(true);
    });
  });
});
