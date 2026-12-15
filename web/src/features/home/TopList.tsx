import { useQuery } from "@tanstack/react-query";
import { useId, type ReactNode, type Ref } from "react";
import { useSearchParams } from "react-router";

import type { ApiClient } from "../../api/client";
import { call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { useViewer } from "../../api/viewer";
import { Skeleton } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import { formatCount } from "../../format";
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

// useChart is one page of a chart for a timeframe.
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
    enabled,
  });
}

// Fill is where a lead tile takes the height the rows beside it leave (docs/design.md, Lead entry): from 1280 px on
// the overview, 1024 px in the top-25 dialog. There the tile is a size container and its art the largest square in
// it (the lesser of its width and height); below, on its own, the art is the column's width, at most 24 rem. Literal
// classes, for Tailwind.
export type Fill = "xl" | "lg";

const FILL_TILE: Record<Fill, string> = {
  xl: "xl:min-h-0 xl:flex-1 xl:[container-type:size]",
  lg: "lg:min-h-0 lg:flex-1 lg:[container-type:size]",
};
const FILL_ART: Record<Fill, string> = {
  xl: "xl:size-[min(100cqw,100cqh)] xl:max-w-none",
  lg: "lg:size-[min(100cqw,100cqh)] lg:max-w-none",
};

// LEAD_ART is the lead tile's square art box; the cover and the text over it sit inside.
const LEAD_ART = "relative aspect-square w-full max-w-96 overflow-hidden rounded-md";

// LEAD_SHADE is the dark gradient under the lead's text (docs/design.md, Lead entry, layout A): `art-shade` (black)
// at 72 % behind
// the text (the box below its 40 px top padding), fading to transparent over that padding, so white text keeps
// 4.5 : 1 over any art, a white cover included (measured in e2e home.spec.ts).
const LEAD_SHADE =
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

function Cover({ name, lead }: { name: string; lead?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`bg-surface-2 text-muted grid shrink-0 place-items-center font-semibold ${
        lead ? "absolute inset-0 text-3xl" : "size-10 rounded-sm text-[0.8125rem]"
      }`}
    >
      {initials(name)}
    </span>
  );
}

function rank(n: number): string {
  return String(n).padStart(2, "0");
}

// plays is an entry's count with its unit, shown on every entry (docs/design.md, ranked rows): "1,234 plays".
function plays(n: number): string {
  return `${formatCount(n)} ${n === 1 ? "play" : "plays"}`;
}

// RankedRow is a chart entry (docs/design.md): rank (unless `ranked` is false: the overview's artists and albums),
// cover placeholder, name over its sub-line, plays.
export function RankedRow({
  row,
  ranked = true,
  focusRef,
}: {
  row: Row;
  ranked?: boolean;
  focusRef?: Ref<HTMLLIElement> | undefined;
}) {
  return (
    <li
      ref={focusRef}
      tabIndex={focusRef ? -1 : undefined}
      className="border-border hover:bg-surface-2 flex min-h-12 items-center gap-3 border-t px-1 py-1 first:border-t-0"
    >
      {ranked && (
        <span
          data-rank
          className={`w-5 shrink-0 text-right text-[0.75rem] font-medium ${row.rank === 1 ? "text-accent" : "text-muted"}`}
        >
          {rank(row.rank)}
        </span>
      )}
      <Cover name={row.name} />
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

// LeadTile is rank 1 of the artists and albums, in the dialog of every list (docs/design.md, Lead entry): the
// largest square cover that fits, the name, sub-line and plays over its bottom on a dark gradient.
export function LeadTile({
  row,
  ranked = true,
  fill,
}: {
  row: Row;
  ranked?: boolean;
  fill?: Fill | undefined;
}) {
  return (
    <li data-lead="true" className={`mb-2 ${fill ? FILL_TILE[fill] : ""}`}>
      <span data-lead-art className={`block ${LEAD_ART} ${fill ? FILL_ART[fill] : ""}`}>
        <Cover name={row.name} lead />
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

export function RowSkeleton({ ranked = true }: { ranked?: boolean }) {
  return (
    <li
      aria-hidden="true"
      className="border-border flex min-h-12 items-center gap-3 border-t px-1 py-1 first:border-t-0"
    >
      {ranked && <span data-rank className="w-5 shrink-0" />}
      <Skeleton name="top-row" className="size-10 rounded-sm" />
      <span className="flex flex-1 flex-col gap-1.5">
        <Skeleton className="h-3.5 w-3/5" />
        <Skeleton className="h-3 w-2/5" />
      </span>
      <Skeleton className="h-3 w-8" />
    </li>
  );
}

export function LeadSkeleton({ fill }: { fill?: Fill | undefined }) {
  return (
    <li aria-hidden="true" className={`mb-2 ${fill ? FILL_TILE[fill] : ""}`}>
      <span data-lead-art className={`block ${LEAD_ART} ${fill ? FILL_ART[fill] : ""}`}>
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

// listClass: from 1280 px the tracks keep ten rows' height (48 px each) when fewer show, so the lead covers beside
// them keep theirs.
function listClass(kind: ChartKind): string {
  return kind === "tracks" ? `${LIST} xl:min-h-[30rem]` : LIST;
}

export function ListSkeleton({ kind }: { kind: ChartKind }) {
  const lead = hasLead(kind);
  return (
    <ol className={listClass(kind)}>
      {lead && <LeadSkeleton fill="xl" />}
      {Array.from({ length: lead ? SHOWN[kind] - 1 : SHOWN[kind] }, (_, i) => (
        <RowSkeleton key={i} ranked={ranked(kind)} />
      ))}
    </ol>
  );
}

// ListCard is a top list's card: its heading, an action beside it, and the list, as tall as its row of the grid
// (the lead tile's cover takes what is left). The overview's skeleton uses it too, so the cards keep their place
// while the viewer loads (ADR-0005).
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
        busyClassName={listClass(kind)}
        isEmpty={(p) => p.total === 0}
        empty={<p className="text-muted py-6 text-center text-sm">No plays in this timeframe.</p>}
      >
        {(page) => (
          <ol className={listClass(kind)}>
            {page.rows.map((row, i) =>
              i === 0 && hasLead(kind) ? (
                <LeadTile key={row.id} row={row} ranked={ranked(kind)} fill="xl" />
              ) : (
                <RankedRow key={row.id} row={row} ranked={ranked(kind)} />
              ),
            )}
          </ol>
        )}
      </QueryView>
    </ListCard>
  );
}
