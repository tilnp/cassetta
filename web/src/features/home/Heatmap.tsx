import {
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type RefObject,
} from "react";

import type { Schemas } from "../../api/client";
import { Card, Skeleton } from "../../components/ui";
import { formatCount } from "../../format";
import { formatDay } from "../../timeframes";

// FALLBACK_WEEKS is a year, shown until the card's width is known (and where nothing is laid out, as in jsdom).
const FALLBACK_WEEKS = 53;
const DAY = 86_400_000;
// The sizes below are px at the default root size (16 px); the page draws them in rem, so they grow with the root on
// large screens (docs/design.md, Scale on large screens).
const BASE = 16;
const CELL = 14; // an 11 px cell and its 3 px gap (docs/design.md)
const LABELS = 32; // the weekday labels' column (24 px) and its 8 px gap
const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

// rem is a size given in px at the default root size, in rem.
function rem(px: number): string {
  return `${String(px / BASE)}rem`;
}

// rootPx is the root's font size in px: what a rem is now (16 where nothing is laid out, as in jsdom).
function rootPx(): number {
  return parseFloat(getComputedStyle(document.documentElement).fontSize) || BASE;
}

// weeksFor is how many week columns fit a width (px) beside the weekday labels, with a rem of remPx: at least one,
// never a sideways scroll.
export function weeksFor(width: number, remPx = BASE): number {
  const w = (width * BASE) / remPx; // the width at the default root size
  return Math.max(1, Math.floor((w - LABELS + 3) / CELL + 1e-6));
}

// useWeeks measures the element (the card's content, as wide as the card whatever it holds) before the first paint
// and again whenever it resizes, and gives the weeks that fit it.
function useWeeks(ref: RefObject<HTMLDivElement | null>): number {
  const [weeks, setWeeks] = useState(FALLBACK_WEEKS);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => {
      if (el.clientWidth > 0) setWeeks(weeksFor(el.clientWidth, rootPx()));
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [ref]);
  return weeks;
}

const LEVEL_CLASS = ["bg-heat-0", "bg-heat-1", "bg-heat-2", "bg-heat-3", "bg-heat-4"];

// levels maps plays to a heat level: 0 without plays, else 1 to 4 by rank among the shown days with plays (the
// quartiles), so the busiest day is always 4 and a few huge days don't wash out the rest.
export function levels(values: number[]): (plays: number) => number {
  const sorted = [...values].sort((a, b) => a - b);
  return (plays) => {
    if (plays <= 0 || sorted.length === 0) return 0;
    let atMost = 0;
    while (atMost < sorted.length && (sorted[atMost] ?? 0) <= plays) atMost++;
    return Math.max(1, Math.ceil((4 * atMost) / sorted.length));
  };
}

function dateOf(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

function ms(date: string): number {
  return Date.parse(`${date}T00:00:00Z`);
}

function weekday(t: number): number {
  return (new Date(t).getUTCDay() + 6) % 7; // Monday 0
}

function playsText(n: number): string {
  if (n === 0) return "no plays";
  return `${formatCount(n)} ${n === 1 ? "play" : "plays"}`;
}

interface Day {
  date: string;
  plays: number;
  level: number;
  week: number; // column
  weekday: number; // row, Monday 0
}

// layout lays out the last weeks up to today, Monday first: the first column's Monday is weeks - 1 weeks before
// today's week's; the days after today are left out.
function layout(days: Schemas["Heatmap"]["days"], today: string, weeks: number) {
  const end = ms(today);
  const start = end - weekday(end) * DAY - (weeks - 1) * 7 * DAY;
  const byDate = new Map(days.map((d) => [d.date, d.plays]));
  const out: Day[] = [];
  for (let t = start; t <= end; t += DAY) {
    const date = dateOf(t);
    out.push({
      date,
      plays: byDate.get(date) ?? 0,
      level: 0,
      week: Math.floor((t - start) / (7 * DAY)),
      weekday: weekday(t),
    });
  }
  const level = levels(out.map((d) => d.plays).filter((p) => p > 0));
  for (const d of out) d.level = level(d.plays);
  return out;
}

const KEYS: Record<string, (i: number, d: Day) => number> = {
  ArrowLeft: (i) => i - 7,
  ArrowRight: (i) => i + 7,
  ArrowUp: (i) => i - 1,
  ArrowDown: (i) => i + 1,
  Home: (i, d) => i - d.weekday,
  End: (i, d) => i + (6 - d.weekday),
};

// tipPlace keeps the tooltip over the grid's block: above its day, below one in the top two rows; centred on it, but
// starting at its left edge in the first eight weeks and ending at its right edge in the last eight. The grid starts
// 32 px in (the weekday labels). In rem, like the cells.
function tipPlace(day: Day, lastWeek: number): CSSProperties {
  const x = LABELS + day.week * CELL;
  const top = day.weekday < 2 ? (day.weekday + 1) * CELL + 2 : day.weekday * CELL - 30;
  // Up to about 210 px wide: centred, it would overflow the first five weeks' and the last eight's sides.
  if (day.week < 8) return { left: rem(x), top: rem(top), transform: "none" };
  if (day.week > lastWeek - 8)
    return { left: rem(x + 11), top: rem(top), transform: "translateX(-100%)" };
  return { left: rem(x + 5), top: rem(top), transform: "translateX(-50%)" };
}

function daysText(n: number): string {
  return `${formatCount(n)} ${n === 1 ? "day" : "days"}`;
}

// Footer is the line under the grid, aligned with its block: the current streak left (empty while unknown, so it
// keeps its place), the legend right. w-0 min-w-full: as wide as the block, never widening it.
function Footer({ current }: { current?: Schemas["Streak"] | null | undefined }) {
  return (
    <div className="text-muted mt-2 flex h-4 w-0 min-w-full items-center justify-between gap-4 text-[0.75rem] leading-4">
      <span data-current-streak>
        {current !== undefined && `Current streak · ${daysText(current?.days ?? 0)}`}
      </span>
      <span aria-hidden="true" className="flex items-center gap-1">
        <span className="mr-1">Less</span>
        {LEVEL_CLASS.map((c) => (
          <span key={c} className={`block size-[0.6875rem] rounded-[0.125rem] ${c}`} />
        ))}
        <span className="ml-1">More</span>
      </span>
    </div>
  );
}

// Heatmap is the activity card (docs/design.md): plays per day in weekday rows, as many weeks as fit the card's width,
// ending with today; a heat level per day; the current streak and the legend under it. One tab stop: the grid keeps
// focus and points at the active day (aria-activedescendant), which the arrows move (Home and End: its week's Monday
// and Sunday); the active or hovered day shows in a tooltip, and its name carries the date and plays, so colour is
// never the only cue.
export function Heatmap({
  days,
  today,
  current,
}: {
  days: Schemas["Heatmap"]["days"];
  today: string;
  // current is the current streak: null for none, undefined while unknown.
  current?: Schemas["Streak"] | null | undefined;
}) {
  const measured = useRef<HTMLDivElement>(null);
  const weeks = useWeeks(measured);
  const cells = useMemo(() => layout(days, today, weeks), [days, today, weeks]);
  const [active, setActive] = useState(cells.length - 1);
  // A new today (the viewer refetched past midnight) or a new width moves the grid: the active day starts again at
  // today.
  const [seen, setSeen] = useState({ today, weeks });
  if (seen.today !== today || seen.weeks !== weeks) {
    setSeen({ today, weeks });
    setActive(cells.length - 1);
  }
  const [focused, setFocused] = useState(false);
  const [hovered, setHovered] = useState<number | null>(null);
  const id = useId();
  const gridRef = useRef<HTMLDivElement>(null);

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const move = KEYS[e.key];
    const current = cells[active];
    if (!move || !current) return;
    e.preventDefault();
    const to = move(active, current);
    // An arrow past either end stays put; End in this week stops at today.
    const next = e.key === "End" ? Math.min(to, cells.length - 1) : to;
    if (next < 0 || next >= cells.length) return;
    setActive(next);
  }

  const rows = WEEKDAYS.map((_, wd) =>
    cells.map((d, i) => [d, i] as const).filter(([d]) => d.weekday === wd),
  );
  const shown = hovered ?? (focused ? active : null);
  const tip = shown === null ? undefined : cells[shown];
  const cellId = (i: number) => `${id}-day-${String(i)}`;

  return (
    <Card title="Activity" headingId={`${id}-heading`} geometry="heatmap" dense>
      <div ref={measured}>
        {/* The block of labels and grid, centred: equal margins left and right of it. */}
        <div className="relative mx-auto w-max">
          <div className="flex gap-2">
            <div
              aria-hidden="true"
              data-weekdays
              className="text-muted flex w-6 flex-col gap-[0.1875rem] text-[0.6875rem] leading-[0.6875rem]"
            >
              {WEEKDAYS.map((name, wd) => (
                <span key={name} className="h-[0.6875rem]">
                  {wd % 2 === 0 ? name.slice(0, 3) : ""}
                </span>
              ))}
            </div>
            <div
              ref={gridRef}
              role="grid"
              aria-label={`Plays per day, the last ${String(weeks)} weeks`}
              aria-activedescendant={cellId(active)}
              tabIndex={0}
              onKeyDown={onKeyDown}
              onFocus={() => {
                setFocused(true);
              }}
              onBlur={() => {
                setFocused(false);
              }}
              onMouseLeave={() => {
                setHovered(null);
              }}
              className="relative flex flex-col gap-[0.1875rem] rounded-sm"
            >
              {rows.map((row, wd) => (
                <div role="row" key={WEEKDAYS[wd]} className="flex gap-[0.1875rem]">
                  {row.map(([d, i]) => (
                    <span
                      key={d.date}
                      id={cellId(i)}
                      role="gridcell"
                      tabIndex={-1}
                      aria-label={`${formatDay(d.date, true)}: ${playsText(d.plays)}`}
                      aria-selected={focused && i === active ? true : undefined}
                      data-level={d.level}
                      onMouseDown={(e) => {
                        // A click picks the day and keeps focus on the grid (one tab stop).
                        e.preventDefault();
                        setActive(i);
                        gridRef.current?.focus();
                      }}
                      onMouseEnter={() => {
                        setHovered(i);
                      }}
                      className={`block size-[0.6875rem] rounded-[0.125rem] ${LEVEL_CLASS[d.level] ?? ""} ${
                        focused && i === active ? "outline-focus outline-2 outline-offset-1" : ""
                      }`}
                    />
                  ))}
                </div>
              ))}
            </div>
          </div>
          {tip && (
            <div
              role="tooltip"
              className="bg-fg text-bg shadow-float pointer-events-none absolute z-10 rounded-md px-2 py-1 text-[0.75rem] whitespace-nowrap"
              style={tipPlace(tip, cells.at(-1)?.week ?? 0)}
            >
              {formatDay(tip.date, true)} · {playsText(tip.plays)}
            </div>
          )}
          <Footer current={current} />
        </div>
      </div>
    </Card>
  );
}

// HeatmapSkeleton is the card with a block the grid's size, by the same measure, so nothing moves when the days
// arrive.
export function HeatmapSkeleton() {
  const id = useId();
  const measured = useRef<HTMLDivElement>(null);
  const weeks = useWeeks(measured);
  return (
    <Card title="Activity" headingId={`${id}-heading`} geometry="heatmap" dense>
      <div ref={measured}>
        <div className="mx-auto flex w-max gap-2">
          <div className="w-6" />
          <Skeleton
            name="heatmap-grid"
            className="h-[5.9375rem] rounded-sm"
            style={{ width: rem(weeks * CELL - 3) }}
          />
        </div>
        <div className="mt-2 h-4" />
      </div>
    </Card>
  );
}
