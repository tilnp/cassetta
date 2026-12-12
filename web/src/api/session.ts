import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";
import { call } from "./errors";
import { useApi } from "./hooks";

export const sessionKey = ["session"] as const;

export function useSession() {
  const api = useApi();
  return useQuery({
    queryKey: sessionKey,
    queryFn: () => call(api.GET("/api/session")),
    staleTime: Infinity,
  });
}

// After the role changes, every cached answer may differ (a guest's charts leave hidden artists out): drop them all
// but the session itself, which is set to the new role.
function switchRole(client: QueryClient, session: Schemas["Session"]) {
  client.setQueryData(sessionKey, session);
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== sessionKey[0] });
}

export function useLogin() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (password: string) => call(api.POST("/api/session", { body: { password } })),
    onSuccess: (session) => {
      switchRole(client, session);
    },
  });
}

export function useLogout() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => call(api.DELETE("/api/session")),
    onSuccess: () => {
      switchRole(client, { role: "guest" });
    },
  });
}
