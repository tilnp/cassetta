import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";

import { call } from "./errors";
import { useApi } from "./hooks";

export const settingsKey = ["settings"] as const;

export function useSettings() {
  const api = useApi();
  return useQuery({ queryKey: settingsKey, queryFn: () => call(api.GET("/api/settings")) });
}

export function useSaveSchedule() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["SyncSchedule"]) =>
      call(api.PUT("/api/settings/sync-schedule", { body })),
    onSuccess: (syncSchedule) => {
      client.setQueryData<Schemas["Settings"]>(
        settingsKey,
        (old) => old && { ...old, syncSchedule },
      );
    },
  });
}
