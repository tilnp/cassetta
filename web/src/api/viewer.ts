import { hashKey, useQuery } from "@tanstack/react-query";

import type { Schemas } from "./client";
import { call } from "./errors";
import { useApi } from "./hooks";

export const viewerKey = ["viewer"] as const;

// rights is what the viewer may use, without the day.
const rights = (viewer: Schemas["Viewer"]) => hashKey([{ ...viewer, today: null }]);

// useViewer is what the current viewer may use (GET /api/viewer, ADR-0014): timeframe kinds, the heatmap, the kind
// of custom range and today in the configured zone. The layout asks for it at startup with the session; a change of
// role drops it with every other cached answer (session.ts), so it is asked again for the new role. It is also asked
// again every minute and each time the tab becomes visible, as the statistics are (refresh.ts): today moves past
// midnight, and the admin may change the guests' kinds while a guest has the page open; a timezone change asks again
// at once (settings.ts). When what the
// viewer may use has changed, the cached statistics were asked for with other rights, and go: another tab of this browser
// may have signed in and out in between, which a guest's page, not asking for its session, can't see (ADR-0012).
export function useViewer() {
  const api = useApi();
  return useQuery({
    queryKey: viewerKey,
    queryFn: async ({ client }) => {
      const before = client.getQueryData<Schemas["Viewer"]>(viewerKey);
      const viewer = await call(api.GET("/api/viewer"));
      const current = client.getQueryData(viewerKey) === before; // else a change of role dropped this query
      if (before && current && rights(before) !== rights(viewer))
        client.removeQueries({ queryKey: ["stats"] });
      return viewer;
    },
    refetchInterval: 60_000,
    refetchOnWindowFocus: "always",
  });
}
