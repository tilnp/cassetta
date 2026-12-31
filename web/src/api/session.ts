import {
  notifyManager,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";

import type { ApiClient, Schemas } from "./client";
import { ApiError, call } from "./errors";
import { useApi } from "./hooks";
import { followTabs, tellTabs, type Notice } from "./tabs";

export const sessionKey = ["session"] as const;

// How long a check may go unanswered. Others wait for its outcome (recheck), so it must come to one.
const CHECK_LIMIT_MS = 15_000;

async function askSession(api: ApiClient) {
  const limit = new AbortController();
  const timer = setTimeout(() => {
    limit.abort();
  }, CHECK_LIMIT_MS);
  try {
    return await call(api.GET("/api/session", { signal: limit.signal }));
  } finally {
    clearTimeout(timer);
  }
}

// While a tab changes the password, the server ends the browser's session before the answer brings the new cookie: a check in between is answered as a
// guest's. So for a minute, or until the change is over, no tab believes that. The server decides on every request all the same.
const RENEWING_MS = 60_000;
const renewing = new WeakMap<QueryClient, { changes: number; until: number }>(); // the changes that run, this tab's own among them

const isRenewing = (client: QueryClient) => (renewing.get(client)?.until ?? 0) > Date.now();

function expectRenewal(client: QueryClient) {
  const running = isRenewing(client) ? (renewing.get(client)?.changes ?? 0) : 0;
  renewing.set(client, { changes: running + 1, until: Date.now() + RENEWING_MS });
}

function renewalOver(client: QueryClient) {
  const now = renewing.get(client);
  if (now && now.changes > 1) renewing.set(client, { ...now, changes: now.changes - 1 });
  else renewing.delete(client);
}

// useSessionOptions is the one definition of the session's query. When the answer's role isn't the cached one (the
// session has ended on the server), every other cached answer goes first, so the page never shows the admin's answers
// in the guest view. So they do when the first check failed: they were asked for without knowing the role. The other tabs
// are told of an end, unless it was one of them that made this one ask.
function useSessionOptions() {
  const api = useApi();
  return queryOptions({
    queryKey: sessionKey,
    queryFn: async ({ client, signal }) => {
      const before = client.getQueryData<Schemas["Session"]>(sessionKey);
      const session = await askSession(api);
      if (signal.aborted) return session; // canceled by switchRole or recheck: the answer no longer counts
      if (before?.role === "admin" && session.role === "guest" && isRenewing(client)) return before;
      const unknown = !before && (client.getQueryState(sessionKey)?.errorUpdateCount ?? 0) > 0; // a check failed first
      if (unknown || (before && before.role !== session.role)) {
        client.setQueryData(sessionKey, session); // the views learn of the role before they ask again
        dropAnswers(client);
      }
      if (before?.role === "admin" && session.role === "guest" && !told.has(client))
        tellTabs(client, "ended");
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
  return useRole() === "admin";
}

// useRole is the role itself, read the same way; undefined until the session is known.
export function useRole(): Schemas["Session"]["role"] | undefined {
  return useQuery({ ...useSessionOptions(), enabled: false }).data?.role;
}

// dropAnswers drops every cached answer but the session itself: after the role changes, each may differ (a guest's
// charts leave hidden artists out). Resetting a query empties the views that show it and ignores an answer still on its way.
// Removing it would do neither: a view that doesn't render again by itself keeps the removed query and what it held.
// The views ask again once they have rendered with the new role, so that the admin's requests aren't sent as a guest's.
function dropAnswers(client: QueryClient) {
  const dropped = client
    .getQueryCache()
    .findAll({ predicate: (q) => q.queryKey[0] !== sessionKey[0] });
  notifyManager.batch(() => {
    for (const q of dropped) q.reset();
  });
  setTimeout(() => {
    void client.refetchQueries({
      type: "active",
      predicate: (q) => dropped.includes(q) && q.state.data === undefined, // else asked for already
    });
  }, 0);
}

// switchRole sets the session to the new role and drops the other role's answers. A session check still running was
// asked for the old role, so its answer no longer counts.
export function switchRole(client: QueryClient, session: Schemas["Session"]) {
  void client.cancelQueries({ queryKey: sessionKey });
  client.setQueryData(sessionKey, session);
  dropAnswers(client);
}

const isAdmin = (client: QueryClient) =>
  client.getQueryData<Schemas["Session"]>(sessionKey)?.role === "admin";

// refused has the clients with a 401 that no check has been answered after, told those whose check another tab's notice has
// caused, latest each client's newest recheck while it runs, late those with a 401 that came during one.
const refused = new WeakSet<QueryClient>();
const told = new WeakSet<QueryClient>();
const latest = new WeakMap<QueryClient, symbol>();
const late = new WeakSet<QueryClient>();

// recheck asks the server for the session anew. A check still running was asked for before, so its answer no longer counts,
// and only the newest recheck decides what follows.
async function recheck(client: QueryClient) {
  const own = Symbol();
  latest.set(client, own);
  await client.cancelQueries({ queryKey: sessionKey });
  await client.refetchQueries({ queryKey: sessionKey });
  if (latest.get(client) !== own) return;
  latest.delete(client);
  told.delete(client);
  const again = late.delete(client);
  if (!refused.delete(client) || !isAdmin(client)) return;
  if (client.getQueryState(sessionKey)?.status === "error") switchRole(client, { role: "guest" });
  else if (again) checkRefused(client);
  else askAgain(client);
}

// askedAgain has the queries that askAgain has asked for and that haven't been answered since.
const askedAgain = new WeakSet<object>();

// answered notes that a query has an answer. The query client calls it for every one.
export function answered(query: object) {
  askedAgain.delete(query);
}

// askAgain asks again for what the page shows and an older session was refused, once the server has said that this one is
// good: nothing else would. Once only until there is an answer, so that a server that goes on refusing isn't asked for ever.
function askAgain(client: QueryClient) {
  const again = client.getQueryCache().findAll({
    type: "active",
    predicate: (q) => is401(q.state.error) && !askedAgain.has(q),
  });
  for (const q of again) askedAgain.add(q);
  void client.refetchQueries({ type: "active", predicate: (q) => again.includes(q) });
}

const is401 = (error: unknown) => error instanceof ApiError && error.status === 401;

// endSessionOn401: a 401 from any request means that the session it was sent with has ended on the server (idle timeout, a
// password change, a sign-out elsewhere). A newer sign-in in another tab may have replaced that one, so the server is asked:
// when the session has ended, the role becomes guest, the app shows the guest view and the sign-in page instead of a stale
// admin view, and every other cached answer (charts with hidden artists, the viewer's kinds) is dropped. So it is when the
// server can't be asked. When the session is good, what was refused is asked for again.
//
// A 401 while such a check runs, the check's own among them, waits for its outcome: starting anew each time might never
// come to one. That check may have been asked for before the session ended, so if it says the session is good, the server
// is asked once more.
//
// The query client calls it for every query and mutation; a request outside them (the upload) calls it itself.
export function endSessionOn401(client: QueryClient, error: unknown) {
  if (is401(error) && isAdmin(client)) checkRefused(client);
}

function checkRefused(client: QueryClient) {
  refused.add(client);
  if (latest.has(client)) late.add(client);
  else void recheck(client);
}

// heed is what a tab does when another one of this browser has signed in or out, or found its session ended. It always asks
// the server, since a notice may be older than another tab's sign-in, and doesn't wait for the answer to drop what may no
// longer be shown:
//
// - An admin's page loses the admin's answers at a sign-out. Otherwise it keeps its page, and what was typed into it,
//   unless the server says that the session is gone.
// - A guest's page counts as a guest's until the check at a sign-in is answered, but what it asks for comes with the
//   admin's cookie. So the end of a session drops its answers although its role stays the same.
// - A page that doesn't know its role yet can't tell whose answers it has.
// - A session that was renewed is the admin's still, but some answers may have come in between, as a guest's: an admin's page keeps
//   all it shows, and asks for it again.
function heed(client: QueryClient, notice: Notice) {
  if (notice === "renewing") {
    expectRenewal(client);
    return;
  }
  // Not at the others: they may come from a tab that hasn't heard of the change, while it still runs.
  if (notice === "renewed") renewalOver(client);
  else if (notice === "signed-out") renewing.delete(client);
  const session = client.getQueryData<Schemas["Session"]>(sessionKey);
  if (session?.role === "admin") {
    if (notice === "signed-out") switchRole(client, { role: "guest" });
  } else if (!session || notice !== "signed-in") {
    dropAnswers(client);
  }
  told.add(client);
  void recheck(client).then(() => {
    if (notice === "renewed" && isAdmin(client)) void askAllAgain(client);
  });
}

// askAllAgain asks again for everything the page shows, and keeps showing it until the answers are there. A request still on
// its way is given up first: invalidating alone would wait for the answer to one that has none yet, and take a guest's.
async function askAllAgain(client: QueryClient) {
  const predicate = (q: { queryKey: readonly unknown[] }) => q.queryKey[0] !== sessionKey[0];
  await client.cancelQueries({ predicate });
  await client.invalidateQueries({ predicate });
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

// signedIn is what a tab does once the server has started a session for it.
export function signedIn(
  client: QueryClient,
  session: Schemas["Session"],
  notice: Notice = "signed-in",
) {
  switchRole(client, session);
  tellTabs(client, notice);
}

export function useLogin() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (password: string) => call(api.POST("/api/session", { body: { password } })),
    onSuccess: (session) => {
      signedIn(client, session);
    },
  });
}

// useChangePassword changes the admin's password. The server then ends every session and gives this browser a new one. What this tab asked for with the old
// cookie may have been answered as a guest's, so it goes, as at a sign-in; the other tabs are told before and after (heed), also
// after a failure: the server may have changed the password although its answer was lost.
export function useChangePassword() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (body: Schemas["PasswordChange"]) => {
      expectRenewal(client);
      tellTabs(client, "renewing");
      try {
        return await call(api.PUT("/api/settings/password", { body }));
      } catch (error) {
        tellTabs(client, "renewed");
        throw error;
      } finally {
        renewalOver(client); // a 401 is asked about at once (endSessionOn401)
      }
    },
    onSuccess: (session) => {
      signedIn(client, session, "renewed");
    },
  });
}

export function useLogout() {
  const api = useApi();
  const client = useQueryClient();
  const signedOut = () => {
    switchRole(client, { role: "guest" });
    tellTabs(client, "signed-out");
  };
  return useMutation({
    mutationFn: () => call(api.DELETE("/api/session")),
    onSuccess: signedOut,
    // Nothing is left to sign out of, so there is nothing to ask the server first.
    onError: (error) => {
      if (is401(error)) signedOut();
    },
  });
}
