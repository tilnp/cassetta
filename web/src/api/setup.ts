import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { Schemas } from "./client";
import { ApiError, call } from "./errors";
import { useApi } from "./hooks";
import { signedIn } from "./session";

export const setupKey = ["setup"] as const;

// useSetupStatus is how far the first-run setup is. Until it is done it is asked for again every minute and each time the tab becomes visible: the
// admin may finish it in another browser, and SetupGate would keep a visitor's page out until then.
export function useSetupStatus() {
  const api = useApi();
  return useQuery({
    queryKey: setupKey,
    queryFn: () => call(api.GET("/api/setup")),
    refetchInterval: (q) => (q.state.data?.complete ? false : 60_000),
    refetchOnWindowFocus: (q) => (q.state.data?.complete ? false : "always"),
  });
}

// useSetFirstPassword sets the admin's password with the setup code and signs this browser in, as useLogin does. A 409 means that one is set
// by now, by another browser or on the server, so the status is asked for again.
export function useSetFirstPassword() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["FirstPasswordRequest"]) =>
      call(api.POST("/api/setup/password", { body })),
    onSuccess: (session) => {
      signedIn(client, session);
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409)
        void client.invalidateQueries({ queryKey: setupKey });
    },
  });
}

export function useRunSetup() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (lbUsername: string) => call(api.POST("/api/setup", { body: { lbUsername } })),
    onSettled: () => client.invalidateQueries(),
  });
}
