import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type ReactNode, type Ref } from "react";
import { Link } from "react-router";

import type { ApiClient } from "../../api/client";
import { call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { ChevronRightIcon } from "../../components/icons";
import { Button, Skeleton } from "../../components/ui";
import { ErrorView, QueryView } from "../../components/ViewState";
import { formatCount } from "../../format";
import { apiQuery, timeframeSearch, type Timeframe } from "../../timeframes";

export type ChartKind = "artists" | "albums" | "tracks";

export const CHART_TITLES: Record<ChartKind, string> = {
  artists: "Top artists",
  albums: "Top albums",
  tracks: "Top tracks",
};

// A chart's entries as the rows show them: an artist alone, an album over its album artist, a track over its credit
// (the artists it was played under most, a guest's without hidden ones, ADR-0012), else its artist.
export interface Row {
  rank: number;
  id: number;
  name: string;
  sub?: string | undefined;
  plays: number;
}

export interface Page {
  total: number;
  rows: Row[];
}

async function fetchChart(
  api: ApiClient,
  kind: ChartKind,
  tf: Timeframe,
  limit: number,
  offset: number,
): Promise<Page> {
  const query = { ...apiQuery(tf), limit, offset };
  switch (kind) {
    case "artists": {
      const r = await call(api.GET("/api/stats/top-artists", { params: { query } }));
      return { total: r.total, rows: r.artists.map((a) => ({ ...a })) };
    }
    case "albums": {
      const r = await call(api.GET("/api/stats/top-releases", { params: { query } }));
      return { total: r.total, rows: r.releases.map((a) => ({ ...a, sub: a.artist.name })) };
    }
    case "tracks": {
      const r = await call(api.GET("/api/stats/top-tracks", { params: { query } }));
      return {
        total: r.total,
        rows: r.tracks.map((t) => ({
          ...t,
          sub: t.credit.length > 0 ? t.credit.map((c) => c.name).join(", ") : t.artist.name,
        })),
      };
    }
  }
}

// useChart is one page of a chart for a timeframe. With keepPage, another page of the same chart and timeframe keeps
// showing until this one arrives (a pager's links, and the focus on one, stay put).
export function useChart(
  kind: ChartKind,
  tf: Timeframe,
  limit: number,
  offset: number,
  { enabled = true, keepPage = false }: { enabled?: boolean; keepPage?: boolean } = {},
) {
  const api = useApi();
  const query = apiQuery(tf);
  return useQuery({
    queryKey: ["stats", kind, query, limit, offset],
    queryFn: () => fetchChart(api, kind, tf, limit, offset),
    enabled,
    placeholderData: (previous, previousQuery) => {
      if (!keepPage || !previousQuery) return undefined;
      const [, k, q] = previousQuery.queryKey;
      return k === kind && JSON.stringify(q) === JSON.stringify(query) ? previous : undefined;
    },
  });
}

// initials are a cover placeholder's letters (docs/design.md): the first character of the first two words.
export function initials(name: string): string {
  return name
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => Array.from(w)[0] ?? "")
    .join("")
    .toUpperCase();
}

function Cover({ name, lead = false }: { name: string; lead?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`bg-surface-2 text-muted grid shrink-0 place-items-center font-semibold ${
        lead ? "aspect-[4/3] w-full rounded-t-md text-3xl" : "size-10 rounded-sm text-[13px]"
      }`}
    >
      {initials(name)}
    </span>
  );
}

function rank(n: number): string {
  return String(n).padStart(2, "0");
}

function plays(n: number) {
  return (
    <>
      {formatCount(n)}
      <span className="sr-only"> {n === 1 ? "play" : "plays"}</span>
    </>
  );
}

// RankedRow is a chart entry (docs/design.md): rank, cover placeholder, name over its sub-line, plays.
export function RankedRow({
  row,
  focusRef,
}: {
  row: Row;
  focusRef?: Ref<HTMLLIElement> | undefined;
}) {
  return (
    <li
      ref={focusRef}
      tabIndex={focusRef ? -1 : undefined}
      className="border-border hover:bg-surface-2 flex min-h-14 items-center gap-3 border-t px-1 py-2 first:border-t-0"
    >
      <span
        className={`w-5 shrink-0 text-right text-[12px] font-medium ${row.rank === 1 ? "text-accent" : "text-muted"}`}
      >
        {rank(row.rank)}
      </span>
      <Cover name={row.name} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-medium" title={row.name}>
          {row.name}
        </span>
        {row.sub && (
          <span className="text-muted truncate text-[13px]" title={row.sub}>
            {row.sub}
          </span>
        )}
      </span>
      <span className="shrink-0 text-[13px]">{plays(row.plays)}</span>
    </li>
  );
}

// LeadTile is rank 1 of the artists and albums (docs/design.md): the cover at 4:3, the name, sub-line and plays on
// a band below it.
function LeadTile({ row }: { row: Row }) {
  return (
    <li data-lead="true" className="border-border mb-2 flex flex-col rounded-md border">
      <Cover name={row.name} lead />
      <span className="bg-surface flex items-end gap-3 rounded-b-md p-3">
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="sr-only">{rank(row.rank)} </span>
          <span className="truncate text-xl font-semibold" title={row.name}>
            {row.name}
          </span>
          {row.sub && (
            <span className="text-muted truncate text-[13px]" title={row.sub}>
              {row.sub}
            </span>
          )}
        </span>
        <span className="text-accent shrink-0 text-[13px] font-medium">{plays(row.plays)}</span>
      </span>
    </li>
  );
}

function RowSkeleton() {
  return (
    <li
      aria-hidden="true"
      className="border-border flex min-h-14 items-center gap-3 border-t px-1 py-2 first:border-t-0"
    >
      <span className="w-5 shrink-0" />
      <Skeleton name="top-row" className="size-10 rounded-sm" />
      <span className="flex flex-1 flex-col gap-1.5">
        <Skeleton className="h-3.5 w-3/5" />
        <Skeleton className="h-3 w-2/5" />
      </span>
      <Skeleton className="h-3 w-8" />
    </li>
  );
}

function LeadSkeleton() {
  return (
    <li aria-hidden="true" className="border-border mb-2 flex flex-col rounded-md border">
      <Skeleton name="top-lead" className="aspect-[4/3] w-full rounded-none rounded-t-md" />
      <span className="flex flex-col gap-1.5 p-3">
        <Skeleton className="h-5 w-3/5" />
        <Skeleton className="h-3 w-2/5" />
      </span>
    </li>
  );
}

const hasLead = (kind: ChartKind) => kind !== "tracks";

export function ListSkeleton({ kind, rows = 10 }: { kind: ChartKind; rows?: number }) {
  const lead = hasLead(kind);
  return (
    <ol className="flex flex-col">
      {lead && <LeadSkeleton />}
      {Array.from({ length: lead ? rows - 1 : rows }, (_, i) => (
        <RowSkeleton key={i} />
      ))}
    </ol>
  );
}

const FIRST = 10;
const MORE = 40;

// ListCard is a top list's card: its heading, an action beside it, and the list. The overview's skeleton uses it too,
// so the cards keep their place while the viewer loads (ADR-0005).
export function ListCard({
  kind,
  action,
  children,
}: {
  kind: ChartKind;
  action?: ReactNode;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section
      aria-labelledby={`${id}-heading`}
      data-geometry={`top-${kind}`}
      className="border-border bg-surface flex min-w-0 flex-col rounded-lg border p-4 sm:p-5"
    >
      <div className="mb-3 flex items-baseline justify-between gap-3">
        <h2 id={`${id}-heading`} className="text-[15px] leading-5 font-semibold">
          {CHART_TITLES[kind]}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}

// TopList is one of the overview's top lists (docs/design.md): its first ten (artists and albums: a lead tile and
// nine rows), "Show more" appending entries 11 to 50 in place (focus to the 11th, the count announced) and "Show
// less"; "View all" opens the full chart for the same timeframe when there are more than ten.
export function TopList({ kind, timeframe }: { kind: ChartKind; timeframe: Timeframe }) {
  const search = timeframeSearch(timeframe);
  const [expanded, setExpanded] = useState(false);
  const [announced, setAnnounced] = useState<"more" | "less" | null>(null);
  // Another timeframe starts collapsed and says nothing, even one shown expanded before.
  const [shownFor, setShownFor] = useState(search);
  if (shownFor !== search) {
    setShownFor(search);
    setExpanded(false);
    setAnnounced(null);
  }
  const first = useChart(kind, timeframe, FIRST, 0);
  const total = first.data?.total ?? 0;
  const more = useChart(kind, timeframe, MORE, FIRST, { enabled: expanded && total > FIRST });
  const eleventh = useRef<HTMLLIElement>(null);
  const focusPending = useRef(false);
  const title = CHART_TITLES[kind];
  const noun = kind === "albums" ? "albums" : kind;

  // Once entries 11 to 50 show (fetched now, or already cached from an earlier "Show more"), focus moves to the 11th.
  useEffect(() => {
    if (focusPending.current && expanded && more.data) {
      focusPending.current = false;
      eleventh.current?.focus();
    }
  }, [expanded, more.data]);

  const showing = (n: number) => `Showing ${formatCount(n)} of ${formatCount(total)} ${noun}`;
  let announce = "";
  if (announced === "less") announce = showing(FIRST);
  if (announced === "more" && expanded && more.data)
    announce = showing(FIRST + more.data.rows.length);

  return (
    <ListCard
      kind={kind}
      action={
        total > FIRST && (
          <Link
            to={`/top/${kind}?${search}`}
            aria-label={`View all ${noun}`}
            className="text-muted hover:text-fg flex items-center gap-0.5 text-[13px] font-medium"
          >
            View all
            <ChevronRightIcon size={16} />
          </Link>
        )
      }
    >
      <QueryView
        query={first}
        label={`the ${title.toLowerCase()}`}
        skeleton={<ListSkeleton kind={kind} />}
        isEmpty={(p) => p.total === 0}
        empty={<p className="text-muted py-6 text-center text-sm">No plays in this timeframe.</p>}
      >
        {(page) => (
          <>
            <ol className="flex flex-col">
              {page.rows.map((row, i) =>
                i === 0 && hasLead(kind) ? (
                  <LeadTile key={row.id} row={row} />
                ) : (
                  <RankedRow key={row.id} row={row} />
                ),
              )}
              {expanded &&
                more.data?.rows.map((row, i) => (
                  <RankedRow key={row.id} row={row} focusRef={i === 0 ? eleventh : undefined} />
                ))}
              {expanded &&
                more.isPending &&
                Array.from({ length: Math.min(MORE, total - FIRST) }, (_, i) => (
                  <RowSkeleton key={i} />
                ))}
            </ol>
            {expanded && more.isError && (
              <ErrorView error={more.error} onRetry={() => void more.refetch()} />
            )}
            {total > FIRST && (
              <Button
                variant="ghost"
                className="mt-2 self-center"
                aria-expanded={expanded}
                onClick={() => {
                  if (expanded) {
                    focusPending.current = false;
                    setExpanded(false);
                    setAnnounced("less");
                  } else {
                    focusPending.current = true;
                    setExpanded(true);
                    setAnnounced("more");
                  }
                }}
              >
                {expanded ? "Show less" : "Show more"}
              </Button>
            )}
            <span role="status" className="sr-only">
              {announce}
            </span>
          </>
        )}
      </QueryView>
    </ListCard>
  );
}
