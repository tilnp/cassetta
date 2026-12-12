import { MutationCache, QueryCache, QueryClient, type DefaultOptions } from "@tanstack/react-query";

import type { Schemas } from "./client";
import { ApiError, shouldRetry } from "./errors";
import { sessionKey } from "./session";

// createQueryClient is the app's query cache. A 401 from any request means the admin session has ended on the server
// (idle timeout, a password change, a sign-out elsewhere): the cached role becomes guest, so the app shows the guest
// view and the sign-in page instead of a stale admin view.
export function createQueryClient(overrides: DefaultOptions = {}): QueryClient {
  const onError = (error: unknown) => {
    if (!(error instanceof ApiError) || error.status !== 401) return;
    if (client.getQueryData<Schemas["Session"]>(sessionKey)?.role === "admin") {
      client.setQueryData<Schemas["Session"]>(sessionKey, { role: "guest" });
    }
  };
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        retry: shouldRetry,
        refetchOnWindowFocus: false,
        staleTime: 30_000,
        ...overrides.queries,
      },
      mutations: { retry: false, ...overrides.mutations },
    },
  });
  return client;
}
