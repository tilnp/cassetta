import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";

import { settings } from "../test/handlers";
import { testQueryClient } from "../test/render";
import { rewindCards } from "../test/rewindCards";
import { server } from "../test/server";
import type { Schemas } from "./client";
import { useRewind } from "./rewind";
import {
  settingsKey,
  useSaveCoverArt,
  useSaveGuestAccess,
  useSaveRewindCards,
  useSaveSchedule,
  useSetTimezone,
} from "./settings";

interface Save {
  path: string;
  use: () => () => Promise<unknown>;
  saved: Partial<Schemas["Settings"]>;
}

const old = settings();
const guestAccess = { ...old.guestAccess, heatmap: !old.guestAccess.heatmap };
const syncSchedule = { enabled: !old.syncSchedule.enabled, intervalHours: 12 as const };
const coverArt = { enabled: !old.coverArt.enabled };
const timezoneRebuild = { ...old.timezoneRebuild, state: "running" as const };

// Each save of the settings: how it is sent, what the server answers, and the member it changes.
const saves: Save[] = [
  {
    path: "sync-schedule",
    use: () => {
      const { mutateAsync } = useSaveSchedule();
      return () => mutateAsync(syncSchedule);
    },
    saved: { syncSchedule },
  },
  {
    path: "guest-access",
    use: () => {
      const { mutateAsync } = useSaveGuestAccess();
      return () => mutateAsync(guestAccess);
    },
    saved: { guestAccess },
  },
  {
    path: "rewind-cards",
    use: () => {
      const { mutateAsync } = useSaveRewindCards();
      return () => mutateAsync({ off: ["duo"] });
    },
    saved: { rewindCards: rewindCards(["duo"]) },
  },
  {
    path: "cover-art",
    use: () => {
      const { mutateAsync } = useSaveCoverArt();
      return () => mutateAsync(coverArt);
    },
    saved: { coverArt },
  },
  {
    path: "timezone",
    use: () => {
      const { mutateAsync } = useSetTimezone();
      return () => mutateAsync("Europe/Ljubljana");
    },
    saved: { timezoneRebuild },
  },
];

describe("a save of the settings", () => {
  it.each(saves)(
    "isn't undone by a read that began before it: $path",
    async ({ path, use, saved }) => {
      let release: () => void = () => undefined;
      const held = new Promise<void>((r) => {
        release = r;
      });
      let answered = 0;
      server.use(
        http.get("/api/settings", async () => {
          await held;
          answered++;
          return HttpResponse.json(old);
        }),
        http.put(`/api/settings/${path}`, () =>
          HttpResponse.json(Object.values(saved)[0] as object),
        ),
      );
      const client = testQueryClient();
      client.setQueryData(settingsKey, old);
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      );
      const { result } = renderHook(use, { wrapper });
      // Read by a page that is left meanwhile, so nothing reads it again.
      const reading = client
        .query({
          queryKey: settingsKey,
          queryFn: async () => (await fetch("/api/settings")).json() as Promise<typeof old>,
          staleTime: 0,
        })
        .catch(() => undefined);
      await act(() => result.current());
      release();
      await waitFor(() => {
        expect(answered).toBe(1);
      });
      await reading;
      await act(() => new Promise((r) => setTimeout(r, 0)));
      expect(client.getQueryData(settingsKey)).toEqual({ ...old, ...saved });
      // What the dropped read would have brought is read again.
      expect(client.getQueryState(settingsKey)?.isInvalidated).toBe(true);
    },
  );
});

// The Rewind that is open while the cards' save runs, for example after its link was pressed.
describe("a save of Rewind's cards", () => {
  it.each(["already answered", "still under way"])(
    "asks again for a Rewind that is open, its first read %s",
    async (first) => {
      let release: () => void = () => undefined;
      const held = new Promise<void>((r) => {
        release = r;
      });
      let reads = 0;
      server.use(
        http.get("/api/rewind/2025", async () => {
          reads++;
          if (reads > 1) return HttpResponse.json({ main: { plays: 2 } });
          if (first === "still under way") await held;
          return HttpResponse.json({ main: { plays: 1 } });
        }),
        http.put("/api/settings/rewind-cards", () => HttpResponse.json(rewindCards(["duo"]))),
      );
      const client = testQueryClient();
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      );
      // Two pages: the save renders only its own again.
      const save = renderHook(() => useSaveRewindCards(), { wrapper });
      const { result } = renderHook(() => useRewind("2025", { enabled: true }), { wrapper });
      await waitFor(() => {
        expect(reads).toBe(1);
        expect(result.current.isSuccess).toBe(first === "already answered");
      });
      await act(() => save.result.current.mutateAsync({ off: ["duo"] }));
      release();
      await waitFor(() => {
        expect(result.current.data?.main.plays).toBe(2);
      });
    },
  );
});
