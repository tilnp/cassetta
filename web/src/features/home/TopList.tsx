import { useQuery } from "@tanstack/react-query";
import { useId, useState, type ReactNode, type Ref } from "react";
import { useSearchParams } from "react-router";

import type { ApiClient, Schemas } from "../../api/client";
import { call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { overviewRefresh } from "../../api/refresh";
import { useViewer } from "../../api/viewer";
import { Skeleton } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import { partsText, type Part } from "../../format";
import { apiQuery, type Timeframe } from "../../timeframes";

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
  cover: Schemas["Cover"] | null;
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

// useChart is one page of a chart for a timeframe, kept current while it is shown (overviewRefresh).
export function useChart(
  kind: ChartKind,
  tf: Timeframe,
  limit: number,
  offset: number,
  { enabled = true }: { enabled?: boolean } = {},
) {
  const api = useApi();
  const query = apiQuery(tf);
  return useQuery({
    queryKey: ["stats", kind, query, limit, offset],
    queryFn: () => fetchChart(api, kind, tf, limit, offset),
    ...overviewRefresh,
    enabled,
  });
}

// LEAD_ART is the lead tile's art: a square as wide as its column (docs/design.md, Lead entry, owner 2026-12-15),
// on the overview and in the dialog; the cover and the text over it sit inside.
const LEAD_ART = "relative aspect-square w-full overflow-hidden rounded-md";

// LEAD_SHADE is the dark gradient under the lead's text (docs/design.md, Lead entry, layout A): `art-shade` (black)
// at 72 % behind
// the text (the box below its 40 px top padding), fading to transparent over that padding, so white text keeps
// 4.5 : 1 over any art, a white cover included (measured in e2e home.spec.ts).
export const LEAD_SHADE =
  "bg-[linear-gradient(to_top,color-mix(in_srgb,var(--color-art-shade)_72%,transparent)_calc(100%-2.5rem),transparent)] pt-10";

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

// ROW_ART is a ranked row's thumbnail (docs/design.md, Ranked list rows): --row-art square, which only the "Show
// more" dialog's columns set from 1024 px (46 px, less in a row too short for it; index.css); elsewhere the
// overview's 40 px.
const ROW_ART = "size-[var(--row-art,2.5rem)] rounded-sm";

// Cover is an entry's art (docs/design.md, Cover art): its initials, and over them in the same box its cover, when it has
// one and once it is loaded. lead fills the box around it.
export function Cover({
  row,
  updatedAt,
  lead,
}: {
  row: Pick<Row, "name" | "cover">;
  updatedAt: number;
  lead?: boolean;
}) {
  const src = lead ? row.cover?.large : row.cover?.small;
  return (
    <span
      aria-hidden="true"
      className={`bg-surface-2 text-muted grid shrink-0 place-items-center overflow-hidden font-semibold ${
        lead ? "absolute inset-0 text-3xl" : `relative ${ROW_ART} text-[0.8125rem]`
      }`}
    >
      {initials(row.name)}
      {src && <Picture key={src} src={src} updatedAt={updatedAt} />}
    </span>
  );
}

// Picture fades the cover at src in when it is loaded. One that fails (every "no cover now" is a 404, ADR-0022) leaves the
// initials, until the chart is asked for again: updatedAt is when it was.
function Picture({ src, updatedAt }: { src: string; updatedAt: number }) {
  const [loaded, setLoaded] = useState(false);
  const [failedAt, setFailedAt] = useState<number>();
  if (failedAt === updatedAt) return null;
  return (
    <img
      src={src}
      alt=""
      loading="lazy"
      decoding="async"
      onLoad={() => {
        setLoaded(true);
      }}
      onError={() => {
        setFailedAt(updatedAt);
      }}
      className={`absolute inset-0 size-full object-cover transition-opacity duration-150 ${loaded ? "opacity-100" : "opacity-0"}`}
    />
  );
}

function rank(n: number): string {
  return String(n).padStart(2, "0");
}

// plays is an entry's count with its unit, shown on every entry (docs/design.md, ranked rows): "1,234 plays".
export function plays(n: number): string {
  return partsText(playsParts(n));
}

export const playsParts = (n: number): Part[] => [n, n === 1 ? " play" : " plays"];

// ROW is a ranked row's box (docs/design.md, Ranked list rows): exactly --row tall (3 rem where nothing sets it), the
// border between rows inside it, so a column of rows has a known length and the lists end level; its parts centred
// in it. A list's first row has none; a row that `continues` the list from another column (the dialog's ranks 6 and
// 16) keeps it while the columns are one (below 1024 px), so every pair of adjacent entries has the same separator.
const ROW = "border-border flex h-[var(--row,3rem)] items-center gap-3 border-t px-1";
const rowClass = (continues: boolean) =>
  `${ROW} ${continues ? "lg:border-t-0" : "first:border-t-0"}`;

// RankedRow is a chart entry (docs/design.md): rank (unless `ranked` is false: the overview's artists and albums),
// cover, name over its sub-line, plays. updatedAt is when the chart was asked for last.
export function RankedRow({
  row,
  updatedAt,
  ranked = true,
  continues = false,
  focusRef,
}: {
  row: Row;
  updatedAt: number;
  ranked?: boolean;
  continues?: boolean;
  focusRef?: Ref<HTMLLIElement> | undefined;
}) {
  return (
    <li
      ref={focusRef}
      tabIndex={focusRef ? -1 : undefined}
      className={`${rowClass(continues)} hover:bg-surface-2`}
    >
      {ranked && (
        <span
          data-rank
          className={`w-5 shrink-0 text-right text-[0.75rem] font-medium ${row.rank === 1 ? "text-accent" : "text-muted"}`}
        >
          {rank(row.rank)}
        </span>
      )}
      <Cover row={row} updatedAt={updatedAt} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-medium" title={row.name}>
          {row.name}
        </span>
        {row.sub && (
          <span className="text-muted truncate text-[0.8125rem]" title={row.sub}>
            {row.sub}
          </span>
        )}
      </span>
      <span className="shrink-0 text-[0.8125rem]">{plays(row.plays)}</span>
    </li>
  );
}

// LeadTile is rank 1 of the artists and albums, in the dialog of every list (docs/design.md, Lead entry): a square
// cover as wide as the column, the name, sub-line and plays over its bottom on a dark gradient.
export function LeadTile({
  row,
  updatedAt,
  ranked = true,
}: {
  row: Row;
  updatedAt: number;
  ranked?: boolean;
}) {
  return (
    <li data-lead="true" className="mb-2">
      <span data-lead-art className={`block ${LEAD_ART}`}>
        <Cover row={row} updatedAt={updatedAt} lead />
        <span
          data-lead-text
          className={`absolute inset-x-0 bottom-0 flex items-end gap-3 px-3 pb-3 text-on-art ${LEAD_SHADE}`}
        >
          <span className="flex min-w-0 flex-1 flex-col">
            {ranked && (
              <span data-rank className="sr-only">
                {rank(row.rank)}{" "}
              </span>
            )}
            <span className="truncate text-xl font-semibold" title={row.name}>
              {row.name}
            </span>
            {row.sub && (
              <span className="text-on-art/85 truncate text-[0.8125rem]" title={row.sub}>
                {row.sub}
              </span>
            )}
          </span>
          <span className="text-on-art/85 shrink-0 text-[0.8125rem] font-medium">
            {plays(row.plays)}
          </span>
        </span>
      </span>
    </li>
  );
}

export function RowSkeleton({
  ranked = true,
  continues = false,
}: {
  ranked?: boolean;
  continues?: boolean;
}) {
  return (
    <li aria-hidden="true" className={rowClass(continues)}>
      {ranked && <span data-rank className="w-5 shrink-0" />}
      <Skeleton name="top-row" className={ROW_ART} />
      <span className="flex flex-1 flex-col gap-1.5">
        <Skeleton className="h-3.5 w-3/5" />
        <Skeleton className="h-3 w-2/5" />
      </span>
      <Skeleton className="h-3 w-8" />
    </li>
  );
}

export function LeadSkeleton() {
  return (
    <li aria-hidden="true" className="mb-2">
      <span data-lead-art className={`block ${LEAD_ART}`}>
        <Skeleton name="top-lead" className="absolute inset-0 rounded-none" />
      </span>
    </li>
  );
}

export const hasLead = (kind: ChartKind) => kind !== "tracks";

// ranked: on the overview only the top tracks show rank numbers (docs/design.md, ranked rows); the dialog shows all.
const ranked = (kind: ChartKind) => kind === "tracks";

// SHOWN is how many entries each list shows on the overview (docs/design.md): the artists' and albums' lead tile and
// four rows beside the tracks' ten rows, so the three columns end at the same line.
export const SHOWN: Record<ChartKind, number> = { artists: 5, albums: 5, tracks: 10 };

// TOP is the "Show more" dialog's length, and the least top-list cap that offers it (GET /api/viewer).
export const TOP = 25;

const LIST = "flex flex-1 flex-col";

export function ListSkeleton({ kind }: { kind: ChartKind }) {
  const lead = hasLead(kind);
  return (
    <ol className={LIST}>
      {lead && <LeadSkeleton />}
      {Array.from({ length: lead ? SHOWN[kind] - 1 : SHOWN[kind] }, (_, i) => (
        <RowSkeleton key={i} ranked={ranked(kind)} />
      ))}
    </ol>
  );
}

// ListCard is a top list's card: its heading, an action beside it, and the list, as tall as its row of the grid
// (full lists fill it exactly: the lead columns are sized so, docs/design.md, Home). The overview's skeleton uses it
// too, so the cards keep their place while the viewer loads (ADR-0005).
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
      className="border-border bg-surface flex h-full min-w-0 flex-col rounded-lg border p-4"
    >
      <div className="mb-2 flex h-6 items-center justify-between gap-3">
        <h2 id={`${id}-heading`} className="text-[0.9375rem] leading-5 font-semibold">
          {CHART_TITLES[kind]}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}

// ShowMore opens the list's top 25 (docs/design.md, "Show more"): it puts the list in the address (`top=artists`),
// a new history entry, so back closes the dialog. Its name says which list.
function ShowMore({ kind }: { kind: ChartKind }) {
  const [, setParams] = useSearchParams();
  const title = CHART_TITLES[kind];
  return (
    <button
      type="button"
      data-show-more={kind}
      className="text-muted hover:text-fg -mr-1.5 h-6 rounded-md px-1.5 text-[0.8125rem] font-medium"
      onClick={() => {
        // The state says the page opened the dialog, so closing it goes back (docs/design.md, URL state).
        setParams(
          (p) => {
            const next = new URLSearchParams(p);
            next.set("top", kind);
            return next;
          },
          { state: { top: kind } },
        );
      }}
    >
      Show more <span className="sr-only">{title.toLowerCase()}</span>
    </button>
  );
}

// TopList is one of the overview's top lists (docs/design.md): the artists' and albums' top 5 (a lead tile and four
// rows), the tracks' top 10, and "Show more" in the header when the list has more and the viewer may load the top 25.
export function TopList({ kind, timeframe }: { kind: ChartKind; timeframe: Timeframe }) {
  const shown = SHOWN[kind];
  const chart = useChart(kind, timeframe, shown, 0);
  const viewer = useViewer();
  const more =
    (viewer.data?.topListLimit ?? 0) >= TOP && (chart.data?.total ?? 0) > shown ? (
      <ShowMore kind={kind} />
    ) : undefined;
  return (
    <ListCard kind={kind} action={more}>
      <QueryView
        query={chart}
        label={`the ${CHART_TITLES[kind].toLowerCase()}`}
        skeleton={<ListSkeleton kind={kind} />}
        busyClassName={LIST}
        isEmpty={(p) => p.total === 0}
        empty={<p className="text-muted py-6 text-center text-sm">No plays in this timeframe.</p>}
      >
        {(page) => (
          <ol className={LIST}>
            {page.rows.map((row, i) =>
              i === 0 && hasLead(kind) ? (
                <LeadTile
                  key={row.id}
                  row={row}
                  updatedAt={chart.dataUpdatedAt}
                  ranked={ranked(kind)}
                />
              ) : (
                <RankedRow
                  key={row.id}
                  row={row}
                  updatedAt={chart.dataUpdatedAt}
                  ranked={ranked(kind)}
                />
              ),
            )}
          </ol>
        )}
      </QueryView>
    </ListCard>
  );
}
