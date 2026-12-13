import { useQuery } from "@tanstack/react-query";

import type { Schemas } from "../../api/client";
import { ApiError, call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { useSession } from "../../api/session";
import { BarsIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { ButtonLink, Skeleton } from "../../components/ui";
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
      <h2 id="totals-heading" className="text-[15px] leading-5 font-semibold">
        All time
      </h2>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        {STATS.map(([label, value]) => (
          <div
            key={label}
            className="border-border bg-surface flex flex-col gap-1 rounded-lg border p-4"
          >
            <dt className="text-muted text-[13px] font-medium">{label}</dt>
            <dd className="text-[28px] leading-8 font-semibold tracking-tight">
              {totals ? (
                value(totals)
              ) : (
                <Skeleton name={`total-${label}`} className="my-0.5 h-7 w-24" />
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
        <EmptyState title="Nothing to show yet" icon={<BarsIcon size={24} />}>
          The owner hasn't made any statistics public.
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
              icon={<BarsIcon size={24} />}
              action={
                admin && (
                  <div className="flex flex-wrap gap-2">
                    <ButtonLink to="/settings#data" variant="primary">
                      Import an export
                    </ButtonLink>
                    <ButtonLink to="/settings#sync">Sync from ListenBrainz</ButtonLink>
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
