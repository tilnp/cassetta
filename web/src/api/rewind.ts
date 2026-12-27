import { useQuery } from "@tanstack/react-query";

import { call } from "./errors";
import { useApi } from "./hooks";
import { overviewRefresh } from "./refresh";

// Rewind's answers are statistics (["stats", …]): whatever drops those or asks for them again, a change of what the viewer
// may open included (viewer.ts), does so with Rewind's.
export const rewindKey = ["stats", "rewind"] as const;

// useRewindPeriods is what the viewer may open in Rewind, which of it has listens and what opens next (GET /api/rewind,
// ADR-0033), kept current as the overview is, so a period that opens at midnight shows in a page left open.
export function useRewindPeriods({ enabled = true }: { enabled?: boolean } = {}) {
  const api = useApi();
  return useQuery({
    queryKey: [...rewindKey, "periods"],
    queryFn: () => call(api.GET("/api/rewind")),
    ...overviewRefresh,
    enabled,
  });
}

// useRewind is a period's cards (GET /api/rewind/{period}), asked for only once the viewer may open it and something was heard in it.
export function useRewind(period: string, { enabled }: { enabled: boolean }) {
  const api = useApi();
  return useQuery({
    queryKey: [...rewindKey, "period", period],
    queryFn: () => call(api.GET("/api/rewind/{period}", { params: { path: { period } } })),
    ...overviewRefresh,
    enabled,
  });
}
