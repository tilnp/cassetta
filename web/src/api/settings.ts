import {
  notifyManager,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";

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

// pageTold ends once the page has heard of a setQueryData before it, which is scheduled the same way.
export const pageTold = () =>
  new Promise<void>((told) => {
    notifyManager.schedule(told);
  });

// stored puts what a save answered into the cached settings. A read that began before it would bring the old ones back, so it is dropped, and
// they are read again: another save's effect may have been in it, such as what guests get of each card of Rewind. It ends once the page has
// been told, so a form never sees its save over with the settings from before it (useChoices).
async function stored(client: QueryClient, saved: Partial<Schemas["Settings"]>) {
  await client.cancelQueries({ queryKey: settingsKey });
  client.setQueryData<Schemas["Settings"]>(settingsKey, (old) => old && { ...old, ...saved });
  void client.invalidateQueries({ queryKey: settingsKey });
  await pageTold();
}

export function useSaveSchedule() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["SyncSchedule"]) =>
      call(api.PUT("/api/settings/sync-schedule", { body })),
    onSuccess: async (syncSchedule) => {
      await stored(client, { syncSchedule });
    },
  });
}

export function useSetTimezone() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (timezone: string) =>
      call(api.PUT("/api/settings/timezone", { body: { timezone } })),
    onSuccess: async (timezoneRebuild) => {
      await stored(client, { timezoneRebuild });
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
    onSuccess: async (guestAccess) => {
      await stored(client, { guestAccess });
    },
  });
}

// useSaveRewindCards stores which cards of Rewind are off. The Rewinds read before still have them, or lack them: they go, so the next
// one is asked for, and one that is open by now is asked for again.
export function useSaveRewindCards() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["RewindCardsOff"]) =>
      call(api.PUT("/api/settings/rewind-cards", { body })),
    onSuccess: async (rewindCards) => {
      await stored(client, { rewindCards });
      void client.resetQueries({ queryKey: rewindKey });
    },
  });
}

// useSaveCoverArt switches covers on or off; the charts are asked for again, as they carry the covers' addresses.
export function useSaveCoverArt() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["CoverArt"]) => call(api.PUT("/api/settings/cover-art", { body })),
    onSuccess: async (coverArt) => {
      await stored(client, { coverArt });
      void client.invalidateQueries({ queryKey: ["stats"] });
    },
  });
}
