import { useQuery } from "@tanstack/react-query";

import { call } from "./errors";
import { useApi } from "./hooks";

export const settingsKey = ["settings"] as const;

export function useSettings() {
  const api = useApi();
  return useQuery({ queryKey: settingsKey, queryFn: () => call(api.GET("/api/settings")) });
}
