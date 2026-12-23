import { MutationCache, QueryCache, QueryClient, type DefaultOptions } from "@tanstack/react-query";

import { shouldRetry } from "./errors";
import { endSessionOn401 } from "./session";

// createQueryClient is the app's query cache. A 401 from any query or mutation ends the admin view (endSessionOn401).
export function createQueryClient(overrides: DefaultOptions = {}): QueryClient {
  const onError = (error: unknown) => {
    endSessionOn401(client, error);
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
