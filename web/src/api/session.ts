import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";
import { ApiError, call } from "./errors";
import { useApi } from "./hooks";

export const sessionKey = ["session"] as const;

export function useSession() {
  const api = useApi();
  return useQuery({
    queryKey: sessionKey,
    queryFn: () => call(api.GET("/api/session")),
    staleTime: Infinity,
  });
}

// useIsAdmin reads the session without asking for it: SetupGate, around every route (AppRoutes' Layout), does that,
// so a page shows the same role the gate decided on. True only once the session is known to be the admin's. Request ids (ADR-0025) are shown only to the admin, who can look them up in the server log; a
// guest, or a session not known yet, sees the generic message alone (ADR-0012 amendment 2026-12-13).
export function useIsAdmin(): boolean {
  const api = useApi();
  const session = useQuery({
    queryKey: sessionKey,
    queryFn: () => call(api.GET("/api/session")),
    staleTime: Infinity,
    enabled: false,
  });
  return session.data?.role === "admin";
}

// After the role changes, every cached answer may differ (a guest's charts leave hidden artists out): drop them all
// but the session itself, which is set to the new role.
export function switchRole(client: QueryClient, session: Schemas["Session"]) {
  client.setQueryData(sessionKey, session);
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] });
}

// endSessionOn401: a 401 from any request means the admin session has ended on the server (idle timeout, a password
// change, a sign-out elsewhere). The cached role becomes guest, so the app shows the guest view and the sign-in page
// instead of a stale admin view, and every other cached answer (charts with hidden artists, the viewer's kinds) is
// dropped. The query client calls it for every query and mutation; a request outside them (the upload) calls it itself.
export function endSessionOn401(client: QueryClient, error: unknown) {
  if (!(error instanceof ApiError) || error.status !== 401) return;
  if (client.getQueryData<Schemas["Session"]>(sessionKey)?.role === "admin")
    switchRole(client, { role: "guest" });
}

export function useLogin() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (password: string) => call(api.POST("/api/session", { body: { password } })),
    onSuccess: (session) => {
      switchRole(client, session);
    },
  });
}

export function useLogout() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => call(api.DELETE("/api/session")),
    onSuccess: () => {
      switchRole(client, { role: "guest" });
    },
  });
}
