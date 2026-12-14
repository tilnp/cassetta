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

// formatListeningTime is listening time in a unit, short for the tile and long for screen readers. Minutes are
// whole (rounded down, like a clock); hours and days carry one decimal below 100.
export function formatListeningTime(ms: number, unit: TimeUnit): { short: string; long: string } {
  const minutes = Math.floor(ms / 60_000);
  switch (unit) {
    case "minutes": {
      const n = formatCount(minutes);
      return { short: `${n} min`, long: `${n} ${minutes === 1 ? "minute" : "minutes"}` };
    }
    case "hours": {
      const n = figure(ms / 3_600_000);
      return { short: `${n} h`, long: `${n} ${n === "1" ? "hour" : "hours"}` };
    }
    case "days": {
      const n = figure(ms / 86_400_000);
      const text = `${n} ${n === "1" ? "day" : "days"}`;
      return { short: text, long: text };
    }
  }
}

function days(n: number): string {
  return `${formatCount(n)} ${n === 1 ? "day" : "days"}`;
}

// ListeningTime is the tile's figure as a button (owner, PR #11): each press shows the next unit, minutes → hours →
// days, always starting in minutes. Its name says what a press does; the new value is announced politely.
function ListeningTime({ ms }: { ms: number }) {
  const [unit, setUnit] = useState<TimeUnit>("minutes");
  const [announce, setAnnounce] = useState("");
  const shown = formatListeningTime(ms, unit);
  return (
    <>
      <button
        type="button"
        className="hover:bg-surface-2 -mx-1 block rounded-md px-1 text-left underline decoration-dotted decoration-1 underline-offset-4"
        onClick={() => {
          const next = NEXT[unit];
          setUnit(next);
          setAnnounce(`Listening time: ${formatListeningTime(ms, next).long}`);
        }}
      >
        {/* The name is the content, so it always holds the visible text (WCAG 2.5.3, axe
            label-content-name-mismatch): "Listening time: 2,058 h (2,058 hours). Show in days". */}
        <span className="sr-only">Listening time:</span> {shown.short}
        {shown.long !== shown.short && (
          <>
            {" "}
            <span className="sr-only">({shown.long})</span>
          </>
        )}
        <span className="sr-only">. Show in {NEXT[unit]}</span>
      </button>
      <span className="sr-only" aria-live="polite" data-testid="listening-time-live">
        {announce}
      </span>
    </>
  );
}

// A streak's dates line keeps its place when empty (no dates for this viewer, or still loading), so the tiles are
// as tall either way (ADR-0005); on a narrow tile a range wraps to a second line rather than spilling out.
const DATES =
  "text-muted mt-1 block min-h-[18px] text-[13px] leading-[18px] font-normal tracking-normal";

function StreakFigure({ streak }: { streak: Schemas["Streak"] }) {
  const { first, last } = streak;
  return (
    <>
      {days(streak.days)}
      <span data-streak-dates className={DATES}>
        {first && last
          ? first === last
            ? formatDay(first)
            : `${formatDay(first)} – ${formatDay(last)}`
          : null}
      </span>
    </>
  );
}

interface Tile {
  label: string;
  value: (t: Schemas["Totals"], s: Schemas["Streaks"]) => ReactNode;
  dated?: boolean;
}

const TOTALS: Tile[] = [
  { label: "Plays", value: (t) => formatCount(t.plays) },
  { label: "Listening time", value: (t) => <ListeningTime ms={t.durationMs} /> },
  { label: "Artists", value: (t) => formatCount(t.artists) },
  { label: "Albums", value: (t) => formatCount(t.releases) },
  { label: "Tracks", value: (t) => formatCount(t.tracks) },
];

const DAYS: Tile[] = [
  { label: "Days active", value: (_, s) => formatCount(s.activeDays) },
  { label: "Average daily plays", value: (_, s) => oneDecimal.format(s.averageDailyPlays) },
  { label: "Longest streak", value: (_, s) => <StreakFigure streak={s.longest} />, dated: true },
  {
    label: "Current streak",
    dated: true,
    value: (_, s) => <StreakFigure streak={s.current ?? { days: 0, first: null, last: null }} />,
  },
];

function Tiles({
  tiles,
  columns,
  totals,
  streaks,
}: {
  tiles: Tile[];
  columns: string;
  totals?: Schemas["Totals"] | undefined;
  streaks?: Schemas["Streaks"] | undefined;
}) {
  return (
    <dl className={`grid grid-cols-2 gap-3 ${columns}`}>
      {tiles.map(({ label, value, dated }) => (
        <div
          key={label}
          className="border-border bg-surface flex flex-col gap-1 rounded-lg border p-4"
        >
          <dt className="text-muted text-[13px] font-medium">{label}</dt>
          <dd className="text-[28px] leading-8 font-semibold tracking-tight">
            {totals && streaks ? (
              value(totals, streaks)
            ) : (
              <>
                {/* Padding, not margins: a margin would collapse into the dates line's. */}
                <span className="block py-0.5">
                  <Skeleton name={`stat-${label}`} className="h-7 w-24" />
                </span>
                {dated && <span data-streak-dates className={DATES} />}
              </>
            )}
          </dd>
        </div>
      ))}
    </dl>
  );
}

// StatsBlock is the overview's all-time stats (docs/design.md): the totals in one row, the days in another (streak
// dates only when the API gives them: a guest without the heatmap gets lengths, ADR-0014). Without data it is the
// same tiles as skeletons.
export function StatsBlock({
  totals,
  streaks,
}: {
  totals?: Schemas["Totals"] | undefined;
  streaks?: Schemas["Streaks"] | undefined;
}) {
  return (
    <section aria-labelledby="totals-heading" className="flex flex-col gap-3" data-geometry="stats">
      <h2 id="totals-heading" className="text-[15px] leading-5 font-semibold">
        All time
      </h2>
      <Tiles
        tiles={TOTALS}
        columns="sm:grid-cols-3 lg:grid-cols-5"
        totals={totals}
        streaks={streaks}
      />
      <Tiles tiles={DAYS} columns="lg:grid-cols-4" totals={totals} streaks={streaks} />
    </section>
  );
}
