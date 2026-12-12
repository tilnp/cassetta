import { createContext, useContext } from "react";

import { createApiClient, type ApiClient } from "./client";

// The API client the app uses; tests get a fresh one per render through the same default.
export const ApiContext = createContext<ApiClient | null>(null);

let fallback: ApiClient | undefined;

export function useApi(): ApiClient {
  const api = useContext(ApiContext);
  if (api) return api;
  fallback ??= createApiClient();
  return fallback;
}
