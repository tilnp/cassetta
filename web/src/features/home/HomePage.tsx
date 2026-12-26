import { useQuery } from "@tanstack/react-query";
import { useId, type ReactNode } from "react";
import { useNavigate, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { overviewRefresh } from "../../api/refresh";
import { useRewindPeriods } from "../../api/rewind";
import { useSession } from "../../api/session";
import { useViewer } from "../../api/viewer";
import { BarsIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { Card } from "../../components/ui";
import { EmptyState, ErrorView } from "../../components/ViewState";
import { parseTimeframe, type Timeframe } from "../../timeframes";
import { periodOfDay } from "../rewind/periods";
import { Heatmap, HeatmapSkeleton } from "./Heatmap";
import { NoListens } from "./NoListens";
import { StatsBlock } from "./StatsBlock";
import { PickerSkeleton, TimeframePicker } from "./TimeframePicker";
import { ListCard, ListSkeleton, TopList, type ChartKind } from "./TopList";
import { TopModal } from "./TopModal";

const ALL_TIME = { timeframe: "all-time" } as const;

// useAllTime reads the overview's all-time statistics: the totals, the streaks and days, and (when the viewer may see
// it) the heatmap. None is asked for unless the viewer may use all time.
// They are kept current while the page stays open (overviewRefresh).
function useAllTime(viewer: Schemas["Viewer"] | undefined) {
  const api = useApi();
  const allTime = viewer?.timeframes.includes("all-time") ?? false;
  const totals = useQuery({
    queryKey: ["stats", "totals", ALL_TIME],
    queryFn: () => call(api.GET("/api/stats/totals", { params: { query: ALL_TIME } })),
    ...overviewRefresh,
    enabled: allTime,
  });
  const streaks = useQuery({
    queryKey: ["stats", "streaks", ALL_TIME],
    queryFn: () => call(api.GET("/api/stats/streaks", { params: { query: ALL_TIME } })),
    ...overviewRefresh,
    enabled: allTime,
  });
  const heatmap = useQuery({
    queryKey: ["stats", "heatmap", ALL_TIME],
    queryFn: () => call(api.GET("/api/stats/heatmap", { params: { query: ALL_TIME } })),
    ...overviewRefresh,
    enabled: allTime && (viewer?.heatmap ?? false),
  });
  return { allTime, totals, streaks, heatmap };
}

type AllTime = ReturnType<typeof useAllTime>;

function Loading({ label }: { label: string }) {
  return (
    <span role="status" className="sr-only">
      Loading {label}
    </span>
  );
}

function Stats({
  totals,
  streaks,
  heatmap,
}: Pick<AllTime, "totals" | "streaks"> & { heatmap: boolean }) {
  // Only without an answer yet: a refresh that fails keeps what is shown (QueryView, for the lists).
  const failed = totals.isLoadingError ? totals.error : streaks.isLoadingError && streaks.error;
  if (failed) {
    return (
      <section aria-labelledby="stats-failed" className="flex flex-col gap-3">
        <h2 id="stats-failed" className="text-[0.9375rem] leading-5 font-semibold">
          All time
        </h2>
        <ErrorView
          error={failed}
          onRetry={() => {
            if (totals.isLoadingError) void totals.refetch();
            if (streaks.isLoadingError) void streaks.refetch();
          }}
        />
      </section>
    );
  }
  if (!totals.data || !streaks.data) {
    return (
      <div aria-busy="true">
        <Loading label="the all-time stats" />
        <StatsBlock heatmap={heatmap} />
      </div>
    );
  }
  return <StatsBlock totals={totals.data} streaks={streaks.data} heatmap={heatmap} />;
}

// daysOpen says what the heatmap's days open in Rewind: their week, or their month where weeks are off or further back than allowed
// (periodOfDay); undefined for a viewer who may open neither.
function daysOpen(rewind: Schemas["Viewer"]["rewind"]): string | undefined {
  const week = rewind.find((r) => r.kind === "week");
  const month = rewind.some((r) => r.kind === "month");
  if (!week && !month) return undefined;
  const either = week && week.from !== null && month;
  const what = either ? "week or month" : week ? "week" : "month";
  return `Click a day to open its ${what} in Rewind, once that ${either ? "is" : `${what} is`} over. On a touch screen, tap the day twice.`;
}

function Activity({
  heatmap,
  streaks,
  viewer,
}: {
  heatmap: AllTime["heatmap"];
  streaks: AllTime["streaks"];
  viewer: Schemas["Viewer"];
}) {
  const id = useId();
  const navigate = useNavigate();
  // What the days open; until it is known, or if it can't be, they open nothing.
  const offers = useRewindPeriods({ enabled: viewer.rewind.length > 0 }).data?.kinds ?? [];
  if (heatmap.isLoadingError) {
    return (
      <Card title="Activity" headingId={id} dense>
        <ErrorView error={heatmap.error} onRetry={() => void heatmap.refetch()} />
      </Card>
    );
  }
  if (!heatmap.data) {
    return (
      <div aria-busy="true">
        <Loading label="the activity" />
        <HeatmapSkeleton />
      </div>
    );
  }
  // The current streak shows under the grid once the streaks answer (null: no streak today).
  return (
    <Heatmap
      days={heatmap.data.days}
      today={viewer.today}
      current={streaks.data ? (streaks.data.current ?? null) : undefined}
      periodOf={(day) => periodOfDay(day, offers)}
      onOpen={(period) => void navigate(`/rewind/${period.address}`)}
      info={daysOpen(viewer.rewind)}
    />
  );
}

// TopRow is the all-time stats and the heatmap (docs/design.md, Home): 2 : 3 with a 32 px gap from 1280 px, stacked
// below; the stats take the row alone when there is no heatmap. 24 px down to the picker (the page's 16 and 8), 16
// from the picker to the lists, so the overview fits a maximized browser on a 1920 × 1080 screen.
// minmax(0, …): the heatmap's grid before it is measured never widens its track.
function TopRow({ heatmap, children }: { heatmap: boolean; children: ReactNode }) {
  return (
    <div
      data-top-row
      className={`mb-2 grid grid-cols-[minmax(0,1fr)] items-start gap-6 xl:gap-8 ${
        heatmap ? "xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]" : ""
      }`}
    >
      {children}
    </div>
  );
}

const CHARTS: readonly ChartKind[] = ["artists", "albums", "tracks"];

function Lists({ timeframe }: { timeframe?: Timeframe }) {
  return (
    // From 1280 px the artists' and albums' columns are --lead wide and the tracks take the rest, so the three end
    // level (docs/design.md, Home, Top lists; index.css sets --row and --lead from the lists' width, a container).
    // minmax(0, …) and min-w-0: a long name is cut short in its card, never widening the grid (a phone's page would
    // scroll sideways).
    <div className="@container">
      <div
        data-top-lists
        className="grid grid-cols-[minmax(0,1fr)] gap-6 md:grid-cols-2 xl:grid-cols-[var(--lead)_var(--lead)_minmax(0,1fr)]"
      >
        {CHARTS.map((kind) => (
          <div
            key={kind}
            className={`min-w-0 ${kind === "tracks" ? "md:col-span-2 xl:col-span-1" : ""}`}
          >
            {timeframe ? (
              <TopList kind={kind} timeframe={timeframe} />
            ) : (
              <ListCard kind={kind}>
                <ListSkeleton kind={kind} />
              </ListCard>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

// NoStatistics is a guest's overview when the admin shows guests no overview period (docs/design.md).
function NoStatistics() {
  return (
    <EmptyState title="Nothing to show yet" icon={<BarsIcon size={24} />}>
      The owner hasn't made any statistics public.
    </EmptyState>
  );
}

// HomePage is the overview (docs/design.md): the all-time stats and the activity heatmap, then the timeframe picker
// and the top lists it drives. What shows follows the viewer (GET /api/viewer): a guest without timeframes gets one
// empty state; the stats need all time, the heatmap the viewer's heatmap too; the picker offers the viewer's kinds.
export function HomePage() {
  const [params] = useSearchParams();
  const viewer = useViewer();
  const admin = useSession({ whileUnknown: true }).data?.role === "admin"; // no error shows here
  const stats = useAllTime(viewer.data);

  // Until the viewer answers, the layout is guessed: the admin always has the heatmap and the six overview kinds, a
  // guest by default the heatmap and three (Month, Year, All); the address says whether the picker has its custom
  // row.
  if (viewer.isPending) {
    return (
      <Page title="Overview" wide>
        <div aria-busy="true" className="flex flex-col gap-4">
          <Loading label="the overview" />
          <TopRow heatmap>
            <StatsBlock />
            <HeatmapSkeleton />
          </TopRow>
          <PickerSkeleton
            segments={admin ? 6 : 3}
            custom={params.get("timeframe") === "custom"}
            wholeMonths={!admin}
          />
          <Lists />
        </div>
      </Page>
    );
  }
  // Only without an answer yet: a failed background check (every minute, ADR-0014) keeps the page as it is.
  if (!viewer.data) {
    return (
      <Page title="Overview" wide>
        <ErrorView error={viewer.error} onRetry={() => void viewer.refetch()} />
      </Page>
    );
  }
  const timeframe = parseTimeframe(params, viewer.data);
  if (!timeframe) {
    return (
      <Page title="Overview" wide>
        <NoStatistics />
      </Page>
    );
  }
  if (stats.totals.data?.plays === 0) {
    return (
      <Page title="Overview" wide>
        <NoListens />
      </Page>
    );
  }
  return (
    <Page title="Overview" wide>
      {stats.allTime && (
        <TopRow heatmap={viewer.data.heatmap}>
          <Stats totals={stats.totals} streaks={stats.streaks} heatmap={viewer.data.heatmap} />
          {viewer.data.heatmap && (
            <Activity heatmap={stats.heatmap} streaks={stats.streaks} viewer={viewer.data} />
          )}
        </TopRow>
      )}
      <TimeframePicker viewer={viewer.data} value={timeframe} />
      <Lists timeframe={timeframe} />
      <TopModal viewer={viewer.data} timeframe={timeframe} />
    </Page>
  );
}
