import type { ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router";

import { useIsAdmin } from "../../api/session";
import { useViewer } from "../../api/viewer";
import { BarsIcon, ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { EmptyState, ErrorView, QueryView } from "../../components/ViewState";
import { formatCount } from "../../format";
import {
  pickerRowInAddress,
  parseTimeframe,
  timeframeSearch,
  type Timeframe,
} from "../../timeframes";
import { NotFoundPage } from "../errors/NotFoundPage";
import { PickerSkeleton, TimeframePicker } from "./TimeframePicker";
import { CHART_TITLES, ListSkeleton, RankedRow, useChart, type ChartKind } from "./TopList";

const PER_PAGE = 50;
const KINDS: readonly ChartKind[] = ["artists", "albums", "tracks"];
const TAB_NAMES: Record<ChartKind, string> = {
  artists: "Artists",
  albums: "Albums",
  tracks: "Tracks",
};

// pageList is the pager's compact list (docs/design.md): the first and last page and the current one's neighbours,
// "…" for each gap.
export function pageList(current: number, last: number): (number | "…")[] {
  const shown = new Set(
    [1, last, current - 1, current, current + 1].filter((p) => p >= 1 && p <= last),
  );
  const out: (number | "…")[] = [];
  let prev = 0;
  for (const p of [...shown].sort((a, b) => a - b)) {
    if (p > prev + 1) out.push("…");
    out.push(p);
    prev = p;
  }
  return out;
}

// The last page whose offset is still an exact integer: a larger one is past the end of any chart all the same.
const MAX_PAGE = Math.floor(Number.MAX_SAFE_INTEGER / PER_PAGE);

// pageOf reads the address's page: a malformed one is the first, one beyond any chart is MAX_PAGE (past the end).
function pageOf(params: URLSearchParams): number {
  const n = Number(params.get("page") ?? "1");
  return Number.isInteger(n) && n >= 1 ? Math.min(n, MAX_PAGE) : 1;
}

function href(kind: ChartKind, tf: Timeframe, page?: number): string {
  const search = timeframeSearch(tf);
  return `/top/${kind}?${search}${page === undefined ? "" : `&page=${String(page)}`}`;
}

const pagerLink =
  "flex min-h-9 min-w-9 items-center justify-center rounded-md px-2 text-[13px] font-medium";

function Pager({
  kind,
  tf,
  page,
  last,
}: {
  kind: ChartKind;
  tf: Timeframe;
  page: number;
  last: number;
}) {
  return (
    <nav aria-label="Pages" className="flex flex-wrap items-center justify-center gap-1">
      {page > 1 && (
        <Link
          to={href(kind, tf, page - 1)}
          aria-label="Previous page"
          className={`${pagerLink} text-muted hover:text-fg hover:bg-surface-2`}
        >
          <ChevronLeftIcon size={16} />
        </Link>
      )}
      {pageList(page, last).map((p, i) =>
        p === "…" ? (
          <span key={`gap-${String(i)}`} aria-hidden="true" className="text-muted px-1">
            …
          </span>
        ) : (
          <Link
            key={p}
            to={href(kind, tf, p)}
            aria-label={`Page ${String(p)}`}
            aria-current={p === page ? "page" : undefined}
            className={`${pagerLink} ${p === page ? "bg-accent-soft text-accent" : "text-muted hover:text-fg hover:bg-surface-2"}`}
          >
            {p}
          </Link>
        ),
      )}
      {page < last && (
        <Link
          to={href(kind, tf, page + 1)}
          aria-label="Next page"
          className={`${pagerLink} text-muted hover:text-fg hover:bg-surface-2`}
        >
          <ChevronRightIcon size={16} />
        </Link>
      )}
    </nav>
  );
}

// Tabs switches between the three charts, keeping the timeframe; without one (the viewer still loading) it is their
// loading layout, the names without links.
function Tabs({ current, tf }: { current?: ChartKind; tf?: Timeframe }) {
  const tab = "-mb-px border-b-2 px-1 pb-2 text-sm font-medium";
  return (
    <nav aria-label="Charts" className="border-border flex gap-4 border-b">
      {KINDS.map((k) =>
        tf ? (
          <Link
            key={k}
            to={href(k, tf)}
            aria-current={k === current ? "page" : undefined}
            className={`${tab} ${
              k === current
                ? "border-accent text-fg"
                : "text-muted hover:text-fg border-transparent"
            }`}
          >
            {TAB_NAMES[k]}
          </Link>
        ) : (
          <span key={k} className={`${tab} text-muted border-transparent`}>
            {TAB_NAMES[k]}
          </span>
        ),
      )}
    </nav>
  );
}

function ChartCard({
  title,
  busy = false,
  children,
}: {
  title: string;
  busy?: boolean;
  children: ReactNode;
}) {
  return (
    <section
      aria-label={title}
      aria-busy={busy || undefined}
      data-geometry="top-page"
      className="border-border bg-surface flex flex-col gap-4 rounded-lg border p-4 sm:p-5"
    >
      {children}
    </section>
  );
}

function Chart({ kind, tf, page }: { kind: ChartKind; tf: Timeframe; page: number }) {
  const chart = useChart(kind, tf, PER_PAGE, (page - 1) * PER_PAGE, { keepPage: true });
  const title = CHART_TITLES[kind];
  return (
    <ChartCard title={title} busy={chart.isPlaceholderData}>
      <QueryView
        query={chart}
        label={`the ${title.toLowerCase()}`}
        skeleton={<ListSkeleton kind="tracks" rows={PER_PAGE} />}
        isEmpty={(p) => p.rows.length === 0}
        empty={
          chart.data && chart.data.total > 0 ? (
            <p className="text-muted py-6 text-center text-sm">
              This page is past the end of the chart.{" "}
              <Link
                to={href(kind, tf, Math.ceil(chart.data.total / PER_PAGE))}
                className="text-accent underline underline-offset-2"
              >
                Go to page {Math.ceil(chart.data.total / PER_PAGE)}
              </Link>
            </p>
          ) : (
            <p className="text-muted py-6 text-center text-sm">No plays in this timeframe.</p>
          )
        }
      >
        {(p) => (
          <>
            <ol aria-label={`${title}, page ${String(page)}`} className="flex flex-col">
              {p.rows.map((row) => (
                <RankedRow key={row.id} row={row} />
              ))}
            </ol>
            <div className="flex flex-col items-center gap-2">
              <Pager
                kind={kind}
                tf={tf}
                page={page}
                last={Math.max(1, Math.ceil(p.total / PER_PAGE))}
              />
              <p className="text-muted text-[13px]">
                {formatCount(p.total)} {p.total === 1 ? kind.slice(0, -1) : kind}
              </p>
            </div>
          </>
        )}
      </QueryView>
    </ChartCard>
  );
}

// NoStatistics is a guest's overview when the admin shows guests no timeframe (docs/design.md).
export function NoStatistics() {
  return (
    <EmptyState title="Nothing to show yet" icon={<BarsIcon size={24} />}>
      The owner hasn't made any statistics public.
    </EmptyState>
  );
}

// TopPage is a full chart (docs/design.md): the picker, tabs for artists, albums and tracks, 50 rows a page with the
// page in the address, so back, reload and shared links keep it.
export function TopPage() {
  const { kind } = useParams();
  const [params] = useSearchParams();
  const viewer = useViewer();
  const admin = useIsAdmin();
  if (!KINDS.includes(kind as ChartKind)) return <NotFoundPage />;
  const chart = kind as ChartKind;
  const title = CHART_TITLES[chart];
  const page = pageOf(params);

  if (viewer.isPending) {
    return (
      <Page title={title}>
        <div aria-busy="true">
          <span role="status" className="sr-only">
            Loading {title.toLowerCase()}
          </span>
          <div className="flex flex-col gap-6">
            <PickerSkeleton
              segments={admin ? 9 : 3}
              row={pickerRowInAddress(params)}
              wholeMonths={!admin}
            />
            <Tabs />
            <ChartCard title={title}>
              <ListSkeleton kind="tracks" rows={PER_PAGE} />
            </ChartCard>
          </div>
        </div>
      </Page>
    );
  }
  // Only without an answer yet: a failed background check (every minute, ADR-0014) keeps the page as it is.
  if (!viewer.data) {
    return (
      <Page title={title}>
        <ErrorView error={viewer.error} onRetry={() => void viewer.refetch()} />
      </Page>
    );
  }
  const tf = parseTimeframe(params, viewer.data);
  if (!tf) {
    return (
      <Page title={title}>
        <NoStatistics />
      </Page>
    );
  }
  return (
    <Page title={title} back={{ to: `/?${timeframeSearch(tf)}`, label: "Overview" }}>
      <TimeframePicker viewer={viewer.data} value={tf} />
      <Tabs current={chart} tf={tf} />
      <Chart kind={chart} tf={tf} page={page} />
    </Page>
  );
}
