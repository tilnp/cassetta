import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";

import type { Schemas } from "./client";
import { ApiError, call } from "./errors";
import { useApi } from "./hooks";
import { followTabs, tellTabs, type Notice } from "./tabs";

export const sessionKey = ["session"] as const;

// useSessionOptions is the one definition of the session's query. When the answer's role isn't the cached one (the
// session has ended on the server), every other cached answer goes first, so the page never shows the admin's answers
// in the guest view. So they do when the first check failed: they were asked for without knowing the role.
function useSessionOptions() {
  const api = useApi();
  return queryOptions({
    queryKey: sessionKey,
    queryFn: async ({ client }) => {
      const state = () => client.getQueryState<Schemas["Session"]>(sessionKey);
      const { data: before, dataUpdateCount: count } = state() ?? {};
      const session = await call(api.GET("/api/session"));
      const current = state()?.dataUpdateCount === count; // else switchRole canceled this check
      const unknown = !before && (state()?.errorUpdateCount ?? 0) > 0; // a check failed first
      if (current && (unknown || (before && before.role !== session.role))) dropAnswers(client);
      return session;
    },
    staleTime: Infinity,
  });
}

// useSession asks for the session once and, while it is the admin's, again every minute and when the window regains
// focus, as the viewer is (viewer.ts): most of the overview's requests answer a guest too, so no 401 would tell a page
// left open that the session has ended. A page that doesn't show a failed first check also asks again while the role is
// unknown (whileUnknown); on one that does, that would replace the error and its Try again.
export function useSession({ whileUnknown = false } = {}) {
  const again = (role: Schemas["Session"]["role"] | undefined) =>
    role === "admin" || (role === undefined && whileUnknown);
  return useQuery({
    ...useSessionOptions(),
    refetchInterval: (q) => (again(q.state.data?.role) ? 60_000 : false),
    refetchOnWindowFocus: (q) => (again(q.state.data?.role) ? "always" : false),
  });
}

// useIsAdmin reads the session without asking for it: SetupGate, around every route (AppRoutes' Layout), does that,
// so a page shows the same role the gate decided on. True only once the session is known to be the admin's. Request ids (ADR-0025) are shown only to the admin, who can look them up in the server log; a
// guest, or a session not known yet, sees the generic message alone (ADR-0012 amendment 2026-12-13).
export function useIsAdmin(): boolean {
  const session = useQuery({ ...useSessionOptions(), enabled: false });
  return session.data?.role === "admin";
}

// dropAnswers drops every cached answer but the session itself: after the role changes, each may differ (a guest's
// charts leave hidden artists out).
function dropAnswers(client: QueryClient) {
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] });
}

// switchRole sets the session to the new role and drops the other role's answers. A session check still running was
// asked for the old role, so its answer no longer counts.
export function switchRole(client: QueryClient, session: Schemas["Session"]) {
  void client.cancelQueries({ queryKey: sessionKey });
  client.setQueryData(sessionKey, session);
  dropAnswers(client);
}

// endSessionOn401: a 401 from any request means the admin session has ended on the server (idle timeout, a password
// change, a sign-out elsewhere). The cached role becomes guest, so the app shows the guest view and the sign-in page
// instead of a stale admin view, and every other cached answer (charts with hidden artists, the viewer's kinds) is
// dropped. The query client calls it for every query and mutation; a request outside them (the upload) calls it itself.
export function endSessionOn401(client: QueryClient, error: unknown) {
  if (!(error instanceof ApiError) || error.status !== 401) return;
  if (client.getQueryData<Schemas["Session"]>(sessionKey)?.role !== "admin") return;
  switchRole(client, { role: "guest" });
  tellTabs(client, "ended");
}

// heed is what a tab does when another one of this browser has signed in or out, or found its session ended.
//
// An admin's page loses the admin's answers at a sign-out, without waiting for the server. A sign-in changes nothing for it.
// When a session has ended it asks the server, since the 401 may be about one that a newer sign-in has replaced.
//
// A guest's page asks for its session at a sign-in. Until that is answered it still counts as a guest's, but what it asks
// for comes with the admin's cookie. So the end of a session empties every view and asks again, although the role stays the
// same: only removing the answers would leave them on the screen, and one still on its way would come through.
function heed(client: QueryClient, notice: Notice) {
  if (client.getQueryData<Schemas["Session"]>(sessionKey)?.role === "admin") {
    if (notice === "signed-out") switchRole(client, { role: "guest" });
    if (notice === "ended") recheck(client);
    return;
  }
  if (notice !== "signed-in") {
    void client.cancelQueries({ queryKey: sessionKey });
    client.setQueryData(sessionKey, { role: "guest" });
    void client.resetQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] });
  }
  if (notice !== "signed-out") recheck(client);
}

// recheck asks for the session anew. A check still running was asked before the notice, so its answer no longer counts.
function recheck(client: QueryClient) {
  void client
    .cancelQueries({ queryKey: sessionKey })
    .then(() => client.refetchQueries({ queryKey: sessionKey }));
}

// useFollowTabs heeds what the browser's other tabs say about the session. The layout uses it, so it works on every page.
export function useFollowTabs() {
  const client = useQueryClient();
  useEffect(
    () =>
      followTabs(client, (notice) => {
        heed(client, notice);
      }),
    [client],
  );
}

export function useLogin() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (password: string) => call(api.POST("/api/session", { body: { password } })),
    onSuccess: (session) => {
      switchRole(client, session);
      tellTabs(client, "signed-in");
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
      tellTabs(client, "signed-out");
    },
  });
}
