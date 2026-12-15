import { useState, type ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { Skeleton } from "../../components/ui";
import { formatCount } from "../../format";
import { formatDay } from "../../timeframes";

export type TimeUnit = "minutes" | "hours" | "days";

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
    unit === "minutes"
      ? formatCount(Math.floor(ms / 60_000))
      : figure(ms / (unit === "hours" ? 3_600_000 : 86_400_000));
  return { figure: n, unit: n === "1" ? unit.slice(0, -1) : unit };
}

// The figure (20/28 600, tabular) and its label after it on the baseline (docs/design.md, Stat figure, inline).
const FIGURE = "text-xl leading-7 font-semibold tracking-tight tabular-nums";
const LABEL = "text-muted text-sm";

// ListeningTime is the first stat as a button, figure and label (owner, PR #11): each press shows the next unit,
// minutes → hours → days, always starting in minutes. Its name says what a press does; the new value is announced.
function ListeningTime({ ms }: { ms: number }) {
  const [unit, setUnit] = useState<TimeUnit>("minutes");
  const [announce, setAnnounce] = useState("");
  const shown = formatListeningTime(ms, unit);
  return (
    <>
      <button
        type="button"
        className="hover:bg-surface-2 -mx-1 flex items-baseline gap-2 rounded-md px-1 text-left"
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
        <span className={`${FIGURE} underline decoration-dotted decoration-1 underline-offset-4`}>
          {shown.figure}
        </span>{" "}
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
  // lastRow: in the three-column grid (a desktop without the heatmap, too narrow for four) the tile starts the last
  // row's second column, so the longest streak after it is the bottom-right tile.
  lastRow?: boolean;
}

const LEFT: Stat[] = [
  {
    label: "Listening time",
    value: (t) => <ListeningTime ms={t.durationMs} />,
    button: true,
  },
  { label: "Plays", value: (t) => formatCount(t.plays) },
  { label: "Tracks", value: (t) => formatCount(t.tracks) },
  { label: "Albums", value: (t) => formatCount(t.releases) },
  { label: "Artists", value: (t) => formatCount(t.artists) },
];

// The longest streak is last: its dates line under it, it is the bottom-right tile in every layout.
const RIGHT: Stat[] = [
  { label: "Days active", value: (_, s) => formatCount(s.activeDays) },
  {
    label: "Average daily plays",
    value: (_, s) => oneDecimal.format(s.averageDailyPlays),
    lastRow: true,
  },
  {
    label: "Longest streak",
    value: (_, s) => (
      <>
        {formatCount(s.longest.days)}
        <span className="sr-only"> {s.longest.days === 1 ? "day" : "days"}</span>
      </>
    ),
    dates: (s) => streakDates(s.longest),
  },
];

// Column is a phone's column of stats; from 768 px it lets its tiles into the block's grid (display: contents), in
// the same order.
function Column({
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
    <dl className="flex min-w-0 flex-col gap-2 md:contents">
      {stats.map(({ label, value, dates, button, lastRow }) => (
        // The label is first in the DOM ("Plays 66,162" to a screen reader) and shows after the figure.
        <div
          key={label}
          className={`flex min-w-0 flex-wrap items-baseline gap-x-2 ${
            row && lastRow ? "md:@max-4xl:col-start-2" : ""
          }`}
        >
          <dt className={button && data ? "sr-only" : LABEL}>
            {button && !data ? "Minutes" : label}
            {button && !data && <span className="sr-only"> listened</span>}
          </dt>
          <dd className={`order-first ${button && data ? "" : FIGURE}`}>
            {data ? (
              value(data.totals, data.streaks)
            ) : (
              // Inline in the figure's line, so the row keeps the figure's baseline and height.
              <span className="inline-block align-middle">
                <Skeleton name={`stat-${label}`} className="h-5 w-16" />
              </span>
            )}
          </dd>
          {dates && (
            <dd
              data-streak-dates
              className="text-muted order-last min-h-[1.125rem] basis-full text-[0.8125rem] leading-[1.125rem]"
            >
              {data ? dates(data.streaks) : null}
            </dd>
          )}
        </div>
      ))}
    </dl>
  );
}

// GRID is the block's layout (docs/design.md, Home). Phones: two columns, the first five stats on the left. From
// 768 px the tiles fill one grid row by row: beside the heatmap 2 columns × 4 rows; without it 4 × 2 when the block
// is 56 rem wide or more, else 3 columns (a container query: the block's width, not the screen's, decides).
const GRID = {
  "beside-heatmap": "grid-cols-2 md:grid-cols-2",
  row: "grid-cols-2 md:@max-4xl:grid-cols-3 @4xl:grid-cols-4",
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
      <div data-stats-layout={layout} className={`grid gap-x-8 md:gap-y-2 ${GRID[layout]}`}>
        <Column stats={LEFT} totals={totals} streaks={streaks} row={!heatmap} />
        <Column stats={RIGHT} totals={totals} streaks={streaks} row={!heatmap} />
      </div>
    </section>
  );
}
