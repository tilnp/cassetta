import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";

import type { Schemas } from "../api/client";
import { createQueryClient } from "../api/query";
import { sessionKey } from "../api/session";
import { AppRoutes } from "../AppRoutes";

// The app's query client (its 401 handling included) without retries or refetches, so a test sees one answer.
export function testQueryClient(): QueryClient {
  return createQueryClient({ queries: { retry: false, staleTime: Infinity } });
}

// renderAt renders ui (the whole app by default) at path, with a fresh query cache and no retries. A role puts that
// session in the cache first, as the app shell would have, for a component rendered on its own.
export function renderAt(
  path: string,
  ui: ReactNode = <AppRoutes />,
  role?: Schemas["Session"]["role"],
) {
  const client = testQueryClient();
  if (role) client.setQueryData(sessionKey, { role });
  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
      </QueryClientProvider>,
    ),
  };
}
