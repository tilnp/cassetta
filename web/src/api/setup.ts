import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { call } from "./errors";
import { useApi } from "./hooks";

export const setupKey = ["setup"] as const;

export function useSetupStatus(enabled = true) {
  const api = useApi();
  return useQuery({ queryKey: setupKey, queryFn: () => call(api.GET("/api/setup")), enabled });
}

export function useRunSetup() {
  const api = useApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (lbUsername: string) => call(api.POST("/api/setup", { body: { lbUsername } })),
    onSettled: () => client.invalidateQueries(),
  });
}
