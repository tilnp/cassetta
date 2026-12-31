import { useState, type CSSProperties, type ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { Skeleton } from "../../components/ui";
import { formatCount } from "../../format";
import { Count } from "../../motion/Count";
import { formatDay } from "../../timeframes";

export type TimeUnit = "minutes" | "hours" | "days";

const UNIT_MS: Record<TimeUnit, number> = { minutes: 60_000, hours: 3_600_000, days: 86_400_000 };

const NEXT: Record<TimeUnit, TimeUnit> = { minutes: "hours", hours: "days", days: "minutes" };

const oneDecimal = new Intl.NumberFormat("en", { maximumFractionDigits: 1 });

// figure is a count: one decimal below 100 (1.5 h), whole above (2,058 h).
function figure(n: number): string {
  return n < 100 ? oneDecimal.format(n) : formatCount(Math.round(n));
}

// formatListeningTime is listening time in a unit: the figure and the unit's word, singular for exactly one.
// Minutes are whole (rounded down, like a clock); hours and days carry one decimal below 100.
export function formatListeningTime(ms: number, unit: TimeUnit): { figure: string; unit: string } {
  const n =
    unit === "minutes" ? formatCount(Math.floor(ms / UNIT_MS.minutes)) : figure(ms / UNIT_MS[unit]);
  return { figure: n, unit: n === "1" ? unit.slice(0, -1) : unit };
}

// The figure (20/28 600, tabular) and its label after it on the baseline (docs/design.md, Stat figure, inline).
const FIGURE = "text-xl leading-7 font-semibold tracking-tight tabular-nums";
const LABEL = "text-muted text-sm";

// ListeningTime is the first stat as a button, figure and label (owner, PR #11): each press shows the next unit,
// minutes → hours → days, always starting in minutes. Its name says what a press does; the new value is announced.
// Rewind's main card has it too, with a larger figure (its class, and its size for what it says) and the unit always under it.
export function ListeningTime({
  ms,
  figure,
  sized,
}: {
  ms: number;
  figure?: string;
  sized?: (figure: string) => CSSProperties;
}) {
  const [unit, setUnit] = useState<TimeUnit>("minutes");
  const [announce, setAnnounce] = useState("");
  const shown = formatListeningTime(ms, unit);
  return (
    <>
      <button
        type="button"
        className={`hover:bg-surface-2 -mx-1 flex cursor-pointer flex-col items-start rounded-md px-1 text-left ${figure ? "" : "md:flex-row md:items-baseline md:gap-2"}`}
        onClick={() => {
          const next = NEXT[unit];
          setUnit(next);
          const value = formatListeningTime(ms, next);
          setAnnounce(`Listening time: ${value.figure} ${value.unit}`);
        }}
      >
        {/* The name holds the visible text (WCAG 2.5.3, axe label-content-name-mismatch): "Listening time:
            2,058 hours. Show in days". */}
        <span className="sr-only">Listening time:</span>{" "}
        {/* The figure in accent says it can be pressed (owner, 2026-12-15, replacing a dotted underline). */}
        <Count
          data-figure
          value={ms / UNIT_MS[unit]}
          text={shown.figure}
          className={`${figure ?? FIGURE} text-accent`}
          style={sized?.(shown.figure)}
        />{" "}
        <span data-unit className={`${LABEL} capitalize`}>
          {shown.unit}
        </span>
        <span className="sr-only">. Show in {NEXT[unit]}</span>
      </button>
      <span className="sr-only" aria-live="polite" data-testid="listening-time-live">
        {announce}
      </span>
    </>
  );
}

function streakDates(s: Schemas["Streak"]): string | null {
  const { first, last } = s;
  if (!first || !last) return null;
  return first === last ? formatDay(first) : `${formatDay(first)} – ${formatDay(last)}`;
}

interface Stat {
  label: string;
  value: (t: Schemas["Totals"], s: Schemas["Streaks"]) => ReactNode;
  // dates is a line under the stat: the longest streak's, kept in place when empty so the column is as tall with
  // dates, without and loading (ADR-0005).
  dates?: (s: Schemas["Streaks"]) => string | null;
  // button: the stat is a button holding its own label (listening time).
  button?: boolean;
  // gapBefore: in the three-column grid (a desktop without the heatmap, too narrow for four), filled by columns, the
  // tile starts the third column's second row, leaving its first cell empty, so the longest streak after it is the
  // bottom-right tile. Only its row is set: the column flow's cursor moves it to the next column.
  gapBefore?: boolean;
}

// The order (owner, 2026-12-15, review 8: albums fifth, artists seventh): the longest streak is last, so in every layout it is the bottom-right tile with its
// dates line under it.
const STATS: Stat[] = [
  {
    label: "Listening time",
    value: (t) => <ListeningTime ms={t.durationMs} />,
    button: true,
  },
  { label: "Plays", value: (t) => <Count value={t.plays} /> },
  { label: "Tracks", value: (t) => <Count value={t.tracks} /> },
  {
    label: "Average daily plays",
    value: (_, s) => (
      <Count value={s.averageDailyPlays} text={oneDecimal.format(s.averageDailyPlays)} />
    ),
  },
  { label: "Albums", value: (t) => <Count value={t.releases} /> },
  { label: "Days active", value: (_, s) => <Count value={s.activeDays} /> },
  { label: "Artists", value: (t) => <Count value={t.artists} />, gapBefore: true },
  {
    label: "Longest streak",
    value: (_, s) => (
      <>
        <Count value={s.longest.days} />
        <span className="sr-only"> {s.longest.days === 1 ? "day" : "days"}</span>
      </>
    ),
    dates: (s) => streakDates(s.longest),
  },
];

// Tiles are the stats' term-and-figure groups, the grid's cells in order: the figure and its label on one baseline
// from 768 px; on a phone the label under the figure, so a tile is as tall whatever its figure's length (a skeleton
// keeps the loaded layout, ADR-0005).
function Tiles({
  stats,
  totals,
  streaks,
  row,
}: {
  stats: Stat[];
  totals?: Schemas["Totals"] | undefined;
  streaks?: Schemas["Streaks"] | undefined;
  row: boolean;
}) {
  const data = totals && streaks ? { totals, streaks } : null;
  return (
    <>
      {stats.map(({ label, value, dates, button, gapBefore }) => (
        // The label is first in the DOM ("Plays 50,240" to a screen reader) and shows after the figure.
        <div
          key={label}
          className={`flex min-w-0 flex-col md:flex-row md:flex-wrap md:items-baseline md:gap-x-2 ${
            row && gapBefore ? "md:@max-4xl:row-start-2" : ""
          }`}
        >
          <dt className={button && data ? "sr-only" : LABEL}>
            {button && !data ? "Minutes" : label}
            {button && !data && <span className="sr-only"> listened</span>}
          </dt>
          {/* Loading, from 768 px: the block asks for one digit's width and grows to 4 rem where there is room, so it
              never pushes a label onto its own line that a short figure leaves beside it (a wide system font). */}
          <dd
            className={`order-first ${button && data ? "" : FIGURE} ${
              data ? "" : "md:max-w-16 md:min-w-0 md:grow md:basis-[1ch]"
            }`}
          >
            {data ? (
              value(data.totals, data.streaks)
            ) : (
              // Inline in the figure's line, so the row keeps the figure's baseline and height.
              <span className="inline-block align-middle md:w-full">
                <Skeleton name={`stat-${label}`} className="h-5 w-16 md:w-full" />
              </span>
            )}
          </dd>
          {dates && (
            <dd
              data-streak-dates
              className="text-muted order-last min-h-[1.125rem] text-[0.8125rem] leading-[1.125rem] md:basis-full"
            >
              {data ? dates(data.streaks) : null}
            </dd>
          )}
        </div>
      ))}
    </>
  );
}

// GRID is the block's layout (docs/design.md, Home): one grid. Phones and beside the heatmap 2 columns × 4 rows,
// filled row by row; without it, from 768 px, filled column by column (owner, 2026-12-15, review 8), 4 × 2 when the
// block is 56 rem wide or more, else 3 × 3 (a container query: the block's width, not the screen's, decides). Rows
// are auto, as tall as their own tiles (1fr rows would make every row the longest streak's height).
const GRID = {
  "beside-heatmap": "grid-cols-2 md:grid-cols-2",
  row: "grid-cols-2 md:grid-flow-col md:@max-4xl:grid-cols-3 md:@max-4xl:grid-rows-[repeat(3,auto)] @4xl:grid-cols-4 @4xl:grid-rows-[repeat(2,auto)]",
} as const;

// StatsBlock is the overview's all-time stats (docs/design.md, Home): no card, the heading then the inline stats,
// the figure before its label, the longest streak last. The longest streak's dates show only when the API gives
// them (a guest without the heatmap gets the length, ADR-0014). Without data it is the same layout with a block per
// figure. heatmap says whether the heatmap sits beside it (the layout differs on a desktop).
export function StatsBlock({
  totals,
  streaks,
  heatmap = true,
}: {
  totals?: Schemas["Totals"] | undefined;
  streaks?: Schemas["Streaks"] | undefined;
  heatmap?: boolean;
}) {
  const layout = heatmap ? "beside-heatmap" : "row";
  return (
    <section
      aria-labelledby="totals-heading"
      className="@container flex flex-col gap-2"
      data-geometry="stats"
    >
      <h2 id="totals-heading" className="text-[0.9375rem] leading-5 font-semibold">
        All time
      </h2>
      <dl data-stats-layout={layout} className={`grid gap-x-8 gap-y-2 ${GRID[layout]}`}>
        <Tiles stats={STATS} totals={totals} streaks={streaks} row={!heatmap} />
      </dl>
    </section>
  );
}
