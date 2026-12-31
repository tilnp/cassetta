import { useMutation, useMutationState, useQuery, useQueryClient } from "@tanstack/react-query";

import { useShortcutsHere } from "../shortcuts/here";
import { call } from "./errors";
import { useApi } from "./hooks";
import { useIsAdmin, useRole } from "./session";
import { pageTold } from "./settings";

export const shortcutsKey = ["shortcuts"] as const;

// useAdminShortcuts reads whether the admin's keyboard shortcuts are on (ADR-0036), again each time the tab gets the focus: another tab or device may have
// changed it. A guest's page asks for nothing.
export function useAdminShortcuts() {
  const api = useApi();
  return useQuery({
    queryKey: shortcutsKey,
    queryFn: () => call(api.GET("/api/settings/keyboard-shortcuts")),
    enabled: useIsAdmin(),
    refetchOnWindowFocus: "always",
  });
}

const switching = ["switch shortcuts"] as const;

// useSwitchingTo is what the admin's are being switched to, until the server has stored or refused it; undefined: nothing is on its way.
export function useSwitchingTo(): boolean | undefined {
  return useMutationState({
    filters: { mutationKey: switching, status: "pending" },
    select: (m) => m.state.variables as boolean,
  }).at(-1);
}

// useShortcutsOn says whether the keyboard shortcuts work for who has the page: the admin's setting, or a guest's choice in this browser. Undefined until it is
// known; then none may work. Off counts at once, before it is stored: a key must not do what somebody has just turned off.
export function useShortcutsOn(): boolean | undefined {
  const role = useRole();
  const admin = useAdminShortcuts().data;
  const to = useSwitchingTo();
  const here = useShortcutsHere();
  if (role === undefined) return undefined;
  if (role !== "admin") return here.on;
  return admin && admin.enabled && to !== false;
}

// useSwitchShortcuts switches the admin's on or off. Changes run one after the other, so the last one counts.
export function useSwitchShortcuts() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationKey: switching,
    scope: { id: "shortcuts" },
    mutationFn: (enabled: boolean) =>
      call(api.PUT("/api/settings/keyboard-shortcuts", { body: { enabled } })),
    onSuccess: async (saved) => {
      await client.cancelQueries({ queryKey: shortcutsKey }); // one that began before would bring the old one back
      if (client.getQueryData(shortcutsKey)) client.setQueryData(shortcutsKey, saved);
      else void client.invalidateQueries({ queryKey: shortcutsKey }); // a restore, or the session's end, dropped it
      await pageTold(); // so the switch never shows the change over with the state from before it
    },
  });
}
