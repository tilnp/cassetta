import { MutationCache, QueryCache, QueryClient, type DefaultOptions } from "@tanstack/react-query";

import { shouldRetry } from "./errors";
import { answered, endSessionOn401 } from "./session";

// createQueryClient is the app's query cache. A 401 from any query or mutation ends the admin view (endSessionOn401).
// Requests are sent also while the browser says it is offline (networkMode): held back, a view would load forever and
// a form's click would take effect on the reconnect. That mode switches off the refetch on a reconnect, so it is
// asked for.
export function createQueryClient(overrides: DefaultOptions = {}): QueryClient {
  const onError = (error: unknown) => {
    endSessionOn401(client, error);
  };
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      onError,
      onSuccess: (_, query) => {
        answered(query);
      },
    }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        networkMode: "always",
        refetchOnReconnect: true,
        retry: shouldRetry,
        refetchOnWindowFocus: false,
        staleTime: 30_000,
        ...overrides.queries,
      },
      mutations: { networkMode: "always", retry: false, ...overrides.mutations },
    },
  });
  return client;
}
