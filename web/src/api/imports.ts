import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { call } from "./errors";
import { useApi } from "./hooks";

// useImportJob follows an import until it ends; once it has ended, the statistics are refetched (it may have ended
// before the first poll).
export function useImportJob(id: number | undefined, pollMs: number) {
  const api = useApi();
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ["imports", id],
    queryFn: () => call(api.GET("/api/imports/{id}", { params: { path: { id: id ?? 0 } } })),
    enabled: id !== undefined,
    refetchInterval: (q) => {
      const s = q.state.data?.status;
      return s === "queued" || s === "running" ? pollMs : false;
    },
  });
  const status = query.data?.status;
  const ended = status === "ok" || status === "failed";
  useEffect(() => {
    if (ended) void client.invalidateQueries({ queryKey: ["stats"] });
  }, [ended, id, client]);
  return query;
}
