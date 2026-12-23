import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";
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

// failRefetch asks for the queries under key again, as a background refresh does, and waits until the page knows that
// it failed (the server or query function under test fails).
export async function failRefetch(client: QueryClient, key: readonly unknown[]) {
  await act(async () => {
    await client.refetchQueries({ queryKey: key });
    await new Promise((r) => setTimeout(r, 0)); // the query cache tells the page in a timer
  });
  for (const q of client.getQueryCache().findAll({ queryKey: key, type: "active" }))
    if (q.state.status !== "error") throw new Error(`${JSON.stringify(q.queryKey)} didn't fail`);
}
