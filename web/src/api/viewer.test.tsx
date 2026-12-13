import { QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";

import { useViewer as answerViewer } from "../test/handlers";
import { testQueryClient } from "../test/render";
import { useLogin } from "./session";
import { useViewer } from "./viewer";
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
});
