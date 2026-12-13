import { Link, useParams, useSearchParams } from "react-router";

import { useViewer } from "../../api/viewer";
import { BarsIcon, ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { EmptyState, ErrorView, QueryView } from "../../components/ViewState";
import { formatCount } from "../../format";
import { parseTimeframe, timeframeSearch, type Timeframe } from "../../timeframes";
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

function pageOf(params: URLSearchParams): number {
  const n = Number(params.get("page") ?? "1");
  return Number.isInteger(n) && n >= 1 ? n : 1;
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

function Chart({ kind, tf, page }: { kind: ChartKind; tf: Timeframe; page: number }) {
  const chart = useChart(kind, tf, PER_PAGE, (page - 1) * PER_PAGE);
  const title = CHART_TITLES[kind];
  return (
    <section
      aria-label={title}
      data-geometry="top-page"
      className="border-border bg-surface flex flex-col gap-4 rounded-lg border p-4 sm:p-5"
    >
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
                {formatCount(p.total)} {kind}
              </p>
            </div>
          </>
        )}
      </QueryView>
    </section>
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
          <PickerSkeleton segments={9} anchored={false} />
        </div>
      </Page>
    );
  }
  if (viewer.isError) {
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
      <nav aria-label="Charts" className="border-border flex gap-4 border-b">
        {KINDS.map((k) => (
          <Link
            key={k}
            to={href(k, tf)}
            aria-current={k === chart ? "page" : undefined}
            className={`-mb-px border-b-2 px-1 pb-2 text-sm font-medium ${
              k === chart ? "border-accent text-fg" : "text-muted hover:text-fg border-transparent"
            }`}
          >
            {TAB_NAMES[k]}
          </Link>
        ))}
      </nav>
      <Chart kind={chart} tf={tf} page={page} />
    </Page>
  );
}
