import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { setAdminLook } from "../theme/page";
import { lookOf } from "../theme/stored";
import type { ApiClient, Schemas } from "./client";
import { ApiError, call } from "./errors";
import { useApi } from "./hooks";
import { sessionKey, useIsAdmin } from "./session";
import { pageTold } from "./settings";

export const themesKey = ["themes"] as const;

// useThemes reads the admin's themes (ADR-0035), again each time the tab gets the focus: another tab or device may have changed them. A guest's page asks for
// nothing. They have a query of their own, so that a theme change is no change of the settings, the viewer or a statistic.
export function useThemes() {
  const api = useApi();
  return useQuery({
    queryKey: themesKey,
    queryFn: () => call(api.GET("/api/settings/themes")),
    enabled: useIsAdmin(),
    refetchOnWindowFocus: "always",
  });
}

// useFollowThemes draws every page with the admin's chosen theme. Once the session is a guest's, the page has this browser's own choice again, and the browser no
// copy of the admin's look. While neither is known (offline, a server that restarts) the page stays as it is. The layout uses it.
export function useFollowThemes() {
  const client = useQueryClient();
  const { data, dataUpdatedAt } = useThemes(); // renders again with every answer about the session (useIsAdmin)
  const role = client.getQueryData<Schemas["Session"]>(sessionKey)?.role;
  useEffect(() => {
    if (role === "guest") setAdminLook(undefined);
    else if (role === "admin" && data)
      setAdminLook(data.active === null ? undefined : lookOf(data.active, data.own));
  }, [role, data, dataUpdatedAt]); // also when an answer is the same as before: another tab may have drawn this one anew in between
}

// useThemeChange is a change of the admin's themes. The answer is all of them, so the page follows it without asking again. Changes run one after the other, so the
// last one counts. An answer that comes after the session's end is dropped with the rest of the admin's.
function useThemeChange<T>(send: (api: ApiClient, change: T) => Promise<Schemas["Themes"]>) {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    scope: { id: "themes" },
    mutationFn: (change: T) => send(api, change),
    onSuccess: async (themes) => {
      await client.cancelQueries({ queryKey: themesKey }); // one that began before would bring the old ones back
      if (client.getQueryData(themesKey)) client.setQueryData(themesKey, themes);
      else void client.invalidateQueries({ queryKey: themesKey }); // a restore, or the session's end, dropped them: ask again, if this is still the admin
      await pageTold(); // so a list never shows the change over with the themes from before it
    },
    // The list is up to date before the caller hears of it: a dialog that closes then finds what is still there for the focus.
    onError: async (error) => {
      if (!(error instanceof ApiError) || ![400, 404].includes(error.status)) return;
      await client.invalidateQueries({ queryKey: themesKey }); // deleted elsewhere, or as many as there can be were made there
      await pageTold();
    },
  });
}

// useSaveTheme adds a theme, or changes the one with the id, and chooses it.
export const useSaveTheme = () =>
  useThemeChange((api, { id, ...body }: Schemas["ThemeInput"] & { id?: string | undefined }) =>
    call(
      id === undefined
        ? api.POST("/api/settings/themes", { body })
        : api.PUT("/api/settings/themes/{themeId}", { params: { path: { themeId: id } }, body }),
    ),
  );

export const useDeleteTheme = () =>
  useThemeChange((api, themeId: string) =>
    call(api.DELETE("/api/settings/themes/{themeId}", { params: { path: { themeId } } })),
  );

export const useChooseTheme = () =>
  useThemeChange((api, theme: string) => call(api.PUT("/api/settings/theme", { body: { theme } })));
