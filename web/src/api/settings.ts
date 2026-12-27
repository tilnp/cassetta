import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";

import { call } from "./errors";
import { useApi } from "./hooks";
import { rewindKey } from "./rewind";
import { viewerKey } from "./viewer";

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
      void client.invalidateQueries({ queryKey: viewerKey }); // today in the new zone
    },
  });
}

export function useSaveGuestAccess() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["GuestAccess"]) =>
      call(api.PUT("/api/settings/guest-access", { body })),
    onSuccess: (guestAccess) => {
      client.setQueryData<Schemas["Settings"]>(
        settingsKey,
        (old) => old && { ...old, guestAccess },
      );
      void client.invalidateQueries({ queryKey: settingsKey }); // what guests get of each card of Rewind follows from it
    },
  });
}

// useSaveRewindCards stores which cards of Rewind are off. The Rewinds read before still have them, or lack them: they go, so the next
// one is asked for.
export function useSaveRewindCards() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["RewindCardsOff"]) =>
      call(api.PUT("/api/settings/rewind-cards", { body })),
    onSuccess: (rewindCards) => {
      client.setQueryData<Schemas["Settings"]>(
        settingsKey,
        (old) => old && { ...old, rewindCards },
      );
      client.removeQueries({ queryKey: rewindKey });
    },
  });
}

// useSaveCoverArt switches covers on or off; the charts are asked for again, as they carry the covers' addresses.
export function useSaveCoverArt() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["CoverArt"]) => call(api.PUT("/api/settings/cover-art", { body })),
    onSuccess: (coverArt) => {
      client.setQueryData<Schemas["Settings"]>(settingsKey, (old) => old && { ...old, coverArt });
      void client.invalidateQueries({ queryKey: ["stats"] });
    },
  });
}
