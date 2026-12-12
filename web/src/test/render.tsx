import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";

import { createQueryClient } from "../api/query";
import { AppRoutes } from "../AppRoutes";

// The app's query client (its 401 handling included) without retries or refetches, so a test sees one answer.
export function testQueryClient(): QueryClient {
  return createQueryClient({ queries: { retry: false, staleTime: Infinity } });
}

// renderAt renders ui (the whole app by default) at path, with a fresh query cache and no retries.
export function renderAt(path: string, ui: ReactNode = <AppRoutes />) {
  const client = testQueryClient();
  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
      </QueryClientProvider>,
    ),
  };
}
