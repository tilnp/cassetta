import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import type { Schemas } from "../../api/client";
import { ApiError, call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { useSession } from "../../api/session";
import { Page } from "../../components/Page";
import { Skeleton } from "../../components/ui";
import { EmptyState, QueryView } from "../../components/ViewState";
import { formatCount, formatDuration } from "../../format";

const STATS = [
  ["Plays", (t: Schemas["Totals"]) => formatCount(t.plays)],
  ["Listening time", (t: Schemas["Totals"]) => formatDuration(t.durationMs)],
  ["Artists", (t: Schemas["Totals"]) => formatCount(t.artists)],
  ["Albums", (t: Schemas["Totals"]) => formatCount(t.releases)],
  ["Tracks", (t: Schemas["Totals"]) => formatCount(t.tracks)],
] as const;

function Totals({ totals }: { totals?: Schemas["Totals"] }) {
  return (
    <section aria-labelledby="totals-heading" className="flex flex-col gap-3">
      <h2 id="totals-heading" className="text-lg font-semibold">
        All time
      </h2>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        {STATS.map(([label, value]) => (
          <div
            key={label}
            className="border-border bg-surface flex flex-col gap-1 rounded-lg border p-4"
          >
            <dt className="text-muted text-sm">{label}</dt>
            <dd className="text-2xl font-semibold tabular-nums">
              {totals ? (
                value(totals)
              ) : (
                <Skeleton name={`total-${label}`} className="my-1 h-6 w-20" />
              )}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

// The overview until M8b brings the timeframe picker, heatmap and charts: the all-time totals, or how to get listens.
export function HomePage() {
  const api = useApi();
  const session = useSession();
  const totals = useQuery({
    queryKey: ["stats", "totals", "all-time"],
    queryFn: () =>
      call(api.GET("/api/stats/totals", { params: { query: { timeframe: "all-time" } } })),
  });
  const admin = session.data?.role === "admin";
  const forbidden = totals.error instanceof ApiError && totals.error.status === 403;

  return (
    <Page title="Overview">
      {forbidden ? (
        <EmptyState title="No statistics to show">
          The admin hasn't made these statistics public.
        </EmptyState>
      ) : (
        <QueryView
          query={totals}
          label="the totals"
          skeleton={<Totals />}
          isEmpty={(t) => t.plays === 0}
          empty={
            <EmptyState
              title="No listens yet"
              action={
                admin && (
                  <div className="flex flex-wrap gap-4">
                    <Link to="/import" className="text-accent underline underline-offset-2">
                      Import an export
                    </Link>
                    <Link to="/settings" className="text-accent underline underline-offset-2">
                      Sync from ListenBrainz
                    </Link>
                  </div>
                )
              }
            >
              {admin
                ? "Import your ListenBrainz export, or sync your listens from ListenBrainz."
                : "There is nothing to show yet."}
            </EmptyState>
          }
        >
          {(t) => <Totals totals={t} />}
        </QueryView>
      )}
    </Page>
  );
}
