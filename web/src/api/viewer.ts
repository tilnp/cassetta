import { useQuery } from "@tanstack/react-query";

import { call } from "./errors";
import { useApi } from "./hooks";

export const viewerKey = ["viewer"] as const;

// useViewer is what the current viewer may use (GET /api/viewer, ADR-0014): timeframe kinds, the heatmap, the kind
// of custom range and today in the configured zone. The layout asks for it at startup with the session; a change of
// role drops it with every other cached answer (session.ts), so it is asked again for the new role.
export function useViewer() {
  const api = useApi();
  return useQuery({
    queryKey: viewerKey,
    queryFn: () => call(api.GET("/api/viewer")),
  });
}
