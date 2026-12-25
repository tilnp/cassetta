import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { useEffect, useRef, useSyncExternalStore } from "react";

import type { Schemas } from "./client";
import { ApiError, call, NetworkError } from "./errors";
import { useApi } from "./hooks";
import { sessionKey } from "./session";

// useDownloadBackup lets the browser download a backup (GET /api/backup): its size isn't known before, so it goes to a
// file as it comes, never through the page's memory. A download can't tell the page why it was refused, so a HEAD
// asks first, which answers as the download would.
export function useDownloadBackup() {
  return useMutation({
    mutationFn: async () => {
      let response: Response;
      try {
        response = await fetch(new URL("/api/backup", window.location.origin), {
          method: "HEAD",
          credentials: "same-origin",
        });
      } catch {
        throw new NetworkError();
      }
      if (!response.ok) throw new ApiError(response.status, undefined, undefined);
      const link = document.createElement("a");
      link.href = "/api/backup";
      link.download = ""; // the server names the file
      link.click();
    },
  });
}

export const restoreKey = ["restore"] as const;

type Restore = Schemas["Restore"];

// The server keeps a failed restore only until it stops (ADR-0019). So when the page has seen a restore run, and the server then
// knows of none or only of an earlier one, the server stopped while it ran.
function known(before: Restore | undefined, now: Restore): Restore {
  const followed = before?.status === "running" || before?.error === "interrupted";
  if (!followed || before.startedAt === null) return now;
  if (now.startedAt !== null && Date.parse(now.startedAt) >= Date.parse(before.startedAt))
    return now;
  return { ...before, status: "failed", error: "interrupted" };
}

function useRestoreOptions() {
  const api = useApi();
  return queryOptions({
    queryKey: restoreKey,
    queryFn: async ({ client }) => {
      const now = await call(api.GET("/api/restore"));
      return known(client.getQueryData<Restore>(restoreKey), now);
    },
  });
}

// useRestore is the running restore or the last one. While one runs, useFollowRestore keeps it current.
export function useRestore() {
  return useQuery(useRestoreOptions());
}

// askForStarted asks the server whether an upload without an answer (a lost connection, a cancel at the last moment) started a
// restore all the same: whether it now knows another one than the page did.
export async function askForStarted(client: QueryClient): Promise<boolean> {
  const before = client.getQueryData<Restore>(restoreKey);
  await client.invalidateQueries({ queryKey: restoreKey });
  const now = client.getQueryData<Restore>(restoreKey);
  return before !== undefined && now !== undefined && now.startedAt !== before.startedAt;
}

// restoreStarted shows the restore an upload has started. An answer still on its way is from before it.
export function restoreStarted(client: QueryClient, restore: Restore) {
  void client.cancelQueries({ queryKey: restoreKey });
  client.setQueryData(restoreKey, restore);
}

// useFollowRestore is the layout's, so it works on every page: it polls a restore the page knows to run, also past a poll that
// fails, and asks for nothing without one. Once it has succeeded, everything else the page knows was of the replaced database. It is
// dropped, and what the page shows is asked for again. The session stays (ADR-0019).
//
// It watches the cache for that running restore, not only its query: signing in removes the query, and an observer of a
// removed one never hears of the restore that comes after.
export function useFollowRestore(pollMs = 1000) {
  const client = useQueryClient();
  const running = useSyncExternalStore(
    (changed) => client.getQueryCache().subscribe(changed),
    () => client.getQueryData<Restore>(restoreKey)?.status === "running",
  );
  const { data } = useQuery({
    ...useRestoreOptions(),
    enabled: running,
    refetchInterval: pollMs,
  });
  const seen = useRef<Restore | undefined>(undefined);
  useEffect(() => {
    const before = seen.current;
    seen.current = data;
    if (before === undefined || data === undefined) return;
    if (!mayHaveReplaced(before, data)) return;
    const kept: unknown[] = [restoreKey[0], sessionKey[0]];
    void client.resetQueries({ predicate: (q) => !kept.includes(q.queryKey[0]) });
  }, [data, client]);
}

// mayHaveReplaced: a restore succeeded between two answers, or one that ran is no longer the last, so its end isn't known.
function mayHaveReplaced(before: Restore, now: Restore): boolean {
  const another = now.startedAt !== before.startedAt;
  const ran = before.status === "running";
  return now.status === "ok" ? another || ran : another && ran;
}
