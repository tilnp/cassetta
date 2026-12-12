import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";

import { call } from "./errors";
import { useApi } from "./hooks";

export const settingsKey = ["settings"] as const;

// useSettings reads the admin's settings; with pollMs, it polls while a timezone rebuild runs.
export function useSettings(pollMs?: number) {
  const api = useApi();
  return useQuery({
    queryKey: settingsKey,
    queryFn: () => call(api.GET("/api/settings")),
    refetchInterval: (q) =>
      pollMs !== undefined && q.state.data?.timezoneRebuild.state === "running" ? pollMs : false,
  });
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

export function useSetTimezone() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (timezone: string) =>
      call(api.PUT("/api/settings/timezone", { body: { timezone } })),
    onSuccess: (timezoneRebuild) => {
      client.setQueryData<Schemas["Settings"]>(
        settingsKey,
        (old) => old && { ...old, timezoneRebuild },
      );
      void client.invalidateQueries({ queryKey: settingsKey });
    },
  });
}

export function useSaveGuestTimeframes() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (guestTimeframes: Schemas["TimeframeKind"][]) =>
      call(api.PUT("/api/settings/guest-timeframes", { body: { guestTimeframes } })),
    onSuccess: ({ guestTimeframes }) => {
      client.setQueryData<Schemas["Settings"]>(
        settingsKey,
        (old) => old && { ...old, guestTimeframes },
      );
    },
  });
}
