import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

import type { Schemas } from "./client";
import { call } from "./errors";
import { useApi } from "./hooks";

export const syncsKey = ["syncs"] as const;

// useSyncs lists the latest runs and polls while one runs; when the last running one ends, the statistics are
// refetched, since the sync may have changed them.
export function useSyncs(pollMs: number) {
  const api = useApi();
  const client = useQueryClient();
  const query = useQuery({
    queryKey: syncsKey,
    queryFn: () => call(api.GET("/api/syncs", { params: { query: { limit: 10 } } })),
    refetchInterval: (q) =>
      q.state.data?.syncs.some((s) => s.status === "running") ? pollMs : false,
  });
  const running = query.data?.syncs.some((s) => s.status === "running") ?? false;
  const wasRunning = useRef(false);
  useEffect(() => {
    if (wasRunning.current && !running) void client.invalidateQueries({ queryKey: ["stats"] });
    wasRunning.current = running;
  }, [running, client]);
  return query;
}

export function useStartSync() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (mode: Schemas["SyncRequest"]["mode"]) =>
      call(api.POST("/api/syncs", { body: { mode } })),
    onSuccess: () => client.invalidateQueries({ queryKey: syncsKey }),
  });
}
