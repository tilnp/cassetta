import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";

import { useViewer as answerViewer } from "../test/handlers";
import { resetTab, showTab, testQueryClient } from "../test/render";
import { createQueryClient } from "./query";
import { useLogin } from "./session";
import { useSetTimezone } from "./settings";
import { useViewer, viewerKey } from "./viewer";
import { http, HttpResponse } from "msw";
import { server } from "../test/server";

describe("useViewer", () => {
  it("reads what the viewer may use, and asks again after the role changes", async () => {
    answerViewer({ timeframes: ["year"], heatmap: false, customRangeWholeMonths: true });
    server.use(http.post("/api/session", () => HttpResponse.json({ role: "admin" })));
    const client = testQueryClient();
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => ({ viewer: useViewer(), login: useLogin() }), { wrapper });
    await waitFor(() => {
      expect(result.current.viewer.data?.timeframes).toEqual(["year"]);
    });
    answerViewer({ heatmap: true });
    result.current.login.mutate("a password long enough");
    await waitFor(() => {
      expect(result.current.viewer.data?.heatmap).toBe(true);
    });
  });

  it("asks again every minute, so today and a guest's kinds follow the server", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      answerViewer({ today: "2026-12-31" });
      const client = testQueryClient();
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      );
      const { result } = renderHook(() => useViewer(), { wrapper });
      await waitFor(() => {
        expect(result.current.data?.today).toBe("2026-12-31");
      });
      answerViewer({ today: "2027-01-01", timeframes: ["year"] }); // past midnight; month taken from guests
      await vi.advanceTimersByTimeAsync(60_000);
      await waitFor(() => {
        expect(result.current.data?.today).toBe("2027-01-01");
      });
      expect(result.current.data?.timeframes).toEqual(["year"]);
    } finally {
      vi.useRealTimers();
    }
  });

  // The overview asks for its statistics each time the tab becomes visible (refresh.ts). When another tab has signed in,
  // they are the admin's, so the viewer must be asked for as often: seeing both changes of rights drops them (ADR-0012).
  it("drops what a guest's page got while another tab was signed in, however short", async () => {
    try {
      answerViewer({ timeframes: ["year"] });
      const client = createQueryClient();
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      );
      const { result } = renderHook(() => useViewer(), { wrapper });
      await waitFor(() => {
        expect(result.current.data?.timeframes).toEqual(["year"]);
      });
      showTab(false);
      answerViewer({ timeframes: ["year", "month"] }); // the other tab signs in
      showTab(true);
      await waitFor(() => {
        expect(result.current.data?.timeframes).toEqual(["year", "month"]);
      });
      client.setQueryData(["stats", "top"], "the admin's");
      client.setQueryData(["stats", "rewind", "periods"], "the admin's");
      answerViewer({ timeframes: ["year"] }); // and out
      await act(() => client.refetchQueries({ queryKey: viewerKey }));
      expect(client.getQueryData(["stats", "top"])).toBeUndefined();
      expect(client.getQueryData(["stats", "rewind", "periods"])).toBeUndefined();
    } finally {
      resetTab();
    }
  });

  it("asks again once the admin changes the timezone", async () => {
    answerViewer({ today: "2026-12-13" });
    server.use(
      http.put("/api/settings/timezone", () =>
        HttpResponse.json({ status: "rebuilding" }, { status: 202 }),
      ),
    );
    const client = testQueryClient();
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => ({ viewer: useViewer(), zone: useSetTimezone() }), {
      wrapper,
    });
    await waitFor(() => {
      expect(result.current.viewer.data?.today).toBe("2026-12-13");
    });
    answerViewer({ today: "2026-12-14" }); // the new zone is already past midnight
    result.current.zone.mutate("Pacific/Kiritimati");
    await waitFor(() => {
      expect(result.current.viewer.data?.today).toBe("2026-12-14");
    });
  });
});
