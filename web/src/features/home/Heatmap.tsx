import {
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";

import type { Schemas } from "../../api/client";
import { InfoButton } from "../../components/InfoButton";
import { Card, Skeleton } from "../../components/ui";
import { formatCount } from "../../format";
import { moves } from "../../motion/timing";
import { formatDay } from "../../timeframes";
import { periodTitle, type Period } from "../rewind/periods";
import { Appearing } from "./Appearing";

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
// and again whenever it resizes, and gives the weeks that fit it; resized: no longer those of the first paint.
function useWeeks(ref: RefObject<HTMLDivElement | null>): { weeks: number; resized: boolean } {
  const [fit, setFit] = useState({ weeks: FALLBACK_WEEKS, resized: false });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = (resized: boolean) => {
      if (el.clientWidth === 0) return;
      const weeks = weeksFor(el.clientWidth, rootPx());
      setFit((was) => (was.weeks === weeks ? was : { weeks, resized }));
    };
    measure(false);
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => {
      measure(true);
    });
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [ref]);
  return fit;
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

// tipPlays is the tooltip's second line: the plays with their unit ("1,234 plays", "1 play", "0 plays").
function tipPlays(n: number): string {
  return `${formatCount(n)} ${n === 1 ? "play" : "plays"}`;
}

const TIP_GAP = 6; // between the square and the tooltip
const TIP_MARGIN = 8; // the least room between the tooltip and the window's edge

// Tip is a day's tooltip (docs/design.md, Heatmap; as in the reference): in the page's body, or in the modal around the heatmap
// (which covers the body), and fixed, so no card clips it; over its square (above it, below only without room there), centred on it but kept inside the window;
// placed again on scroll and resize. Two lines: the date without its weekday, the plays. It ignores the pointer;
// the square's accessible name carries the same and the weekday.
function Tip({ day, anchorId }: { day: Day; anchorId: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const tip = ref.current;
    if (!tip) return;
    const place = () => {
      const cell = document.getElementById(anchorId);
      if (!cell) return;
      const r = cell.getBoundingClientRect();
      const w = tip.offsetWidth;
      const h = tip.offsetHeight;
      const above = r.top - TIP_GAP - h;
      const top = above >= TIP_MARGIN ? above : r.bottom + TIP_GAP;
      const right = document.documentElement.clientWidth - TIP_MARGIN - w;
      const left = Math.max(TIP_MARGIN, Math.min(r.left + r.width / 2 - w / 2, right));
      tip.style.left = `${String(left)}px`;
      tip.style.top = `${String(top)}px`;
    };
    place();
    window.addEventListener("scroll", place, true);
    window.addEventListener("resize", place);
    return () => {
      window.removeEventListener("scroll", place, true);
      window.removeEventListener("resize", place);
    };
  }, [anchorId, day.date, day.plays]);
  return createPortal(
    <div
      ref={ref}
      role="tooltip"
      className="bg-fg text-bg shadow-float pointer-events-none fixed top-0 left-0 z-50 rounded-md transition-none px-2 py-1 text-center text-[0.75rem] leading-4 whitespace-nowrap"
    >
      <div className="font-semibold">{formatDay(day.date)}</div>
      <div>{tipPlays(day.plays)}</div>
    </div>,
    document.getElementById(anchorId)?.closest("dialog") ?? document.body,
  );
}

function daysText(n: number): string {
  return `${formatCount(n)} ${n === 1 ? "day" : "days"}`;
}

// FOOTER is the space under the grid, the skeleton's too: one line, two on phones under 390 px, where a
// long streak and the legend have no room beside each other.
const FOOTER = "mt-2 min-h-4 @max-[20.25rem]:min-h-9";

// Footer is the line under the grid, aligned with its block: the current streak left (empty while unknown, so it
// keeps its place), the legend right. Below 20.25 rem the legend always goes under it, whatever the streak,
// so the skeleton knows the height. w-0 min-w-full: as wide as the block, never widening it.
function Footer({ current }: { current?: Schemas["Streak"] | null | undefined }) {
  return (
    <div
      className={`text-muted ${FOOTER} flex w-0 min-w-full flex-wrap items-center gap-x-3 gap-y-1 text-[0.75rem] leading-4 whitespace-nowrap`}
    >
      <span data-current-streak className="min-h-4">
        {current !== undefined && `Current streak · ${daysText(current?.days ?? 0)}`}
      </span>
      <span
        aria-hidden="true"
        className="ml-auto flex items-center justify-end gap-1 @max-[20.25rem]:w-full"
      >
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
// never the only cue. A day opens its Rewind (periodOf) with a click or Enter; on a touch screen the first tap shows the day, a
// second on the same day opens it.
export function Heatmap({
  days,
  today,
  current,
  periodOf = () => null,
  onOpen,
  info,
}: {
  days: Schemas["Heatmap"]["days"];
  today: string;
  // current is the current streak: null for none, undefined while unknown.
  current?: Schemas["Streak"] | null | undefined;
  // periodOf is the Rewind a day opens, null for none; onOpen opens it.
  periodOf?: (date: string) => Period | null;
  onOpen?: (period: Period) => void;
  // info says what the days open, on a button at the card's top; none where they open nothing.
  info?: string | undefined;
}) {
  const measured = useRef<HTMLDivElement>(null);
  const { weeks, resized } = useWeeks(measured);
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
  // dismissed: Esc closed the tooltip; the next move, hover, tap or focus brings it back.
  const [dismissed, setDismissed] = useState(false);
  // moving: the squares appear, week after week (docs/design.md, Motion), once: those of a new day or a new width are there at once.
  const [moving, setMoving] = useState(() => moves("square"));
  const [firstToday] = useState(today);
  const appearing = moving && !resized && today === firstToday;
  const showAll = () => {
    setMoving(false);
  };
  const id = useId();
  const gridRef = useRef<HTMLDivElement>(null);
  const touch = useRef(false); // the pointer that pressed last is a finger
  const tapped = useRef<string | null>(null); // the day whose tooltip the last tap brought up

  const periods = cells.map((d) => periodOf(d.date));
  const opens = new Map(periods.flatMap((p) => (p ? [[p.address, p]] : [])));

  function open(i: number) {
    const period = periods[i];
    if (period) onOpen?.(period);
  }

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    tapped.current = null;
    if (e.key === "Enter") {
      e.preventDefault();
      open(active);
      return;
    }
    if (e.key === "Escape") {
      if (shown !== null) e.preventDefault();
      setDismissed(true);
      return;
    }
    const move = KEYS[e.key];
    const current = cells[active];
    if (!move || !current) return;
    e.preventDefault();
    const to = move(active, current);
    // An arrow past either end stays put; End in this week stops at today.
    const next = e.key === "End" ? Math.min(to, cells.length - 1) : to;
    if (next < 0 || next >= cells.length) return;
    setActive(next);
    setHovered(null); // the tooltip follows the keys until the pointer moves to a day
    setDismissed(false);
  }

  const rows = WEEKDAYS.map((_, wd) =>
    cells.map((d, i) => [d, i] as const).filter(([d]) => d.weekday === wd),
  );
  const shown = dismissed ? null : (hovered ?? (focused ? active : null));
  const tip = shown === null ? undefined : cells[shown];
  const cellId = (i: number) => `${id}-day-${String(i)}`;
  const periodId = (p: Period) => `${id}-opens-${p.address}`;

  return (
    <Card
      title="Activity"
      headingId={`${id}-heading`}
      geometry="heatmap"
      dense
      info={info && <InfoButton label="About the days">{info}</InfoButton>}
    >
      <div ref={measured} className="@container">
        {/* The block of labels and grid, centred: equal margins left and right of it. */}
        <div className="relative mx-auto w-max">
          <div className="relative flex gap-2">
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
              onPointerDown={(e) => {
                touch.current = e.pointerType === "touch";
                showAll();
              }}
              onClick={(e) => {
                const i = cells.findIndex((_, i) => cellId(i) === (e.target as Element).id);
                const day = cells[i]?.date ?? null; // null between the squares
                if (touch.current && tapped.current !== day) tapped.current = day;
                else open(i);
              }}
              onFocus={() => {
                setFocused(true);
                setDismissed(false);
                showAll();
              }}
              onBlur={() => {
                tapped.current = null;
                setFocused(false);
              }}
              onMouseLeave={() => {
                setHovered(null);
              }}
              className="relative flex flex-col gap-[0.1875rem] rounded-sm"
            >
              {rows.map((row, wd) => (
                <div role="row" key={WEEKDAYS[wd]} className="flex gap-[0.1875rem]">
                  {row.map(([d, i]) => {
                    const period = periods[i];
                    return (
                      <span
                        key={d.date}
                        id={cellId(i)}
                        role="gridcell"
                        tabIndex={-1}
                        aria-label={`${formatDay(d.date, true)}: ${playsText(d.plays)}`}
                        aria-selected={focused && i === active ? true : undefined}
                        aria-describedby={period ? periodId(period) : undefined}
                        data-level={d.level}
                        onMouseDown={(e) => {
                          // A click picks the day and keeps focus on the grid (one tab stop).
                          e.preventDefault();
                          setActive(i);
                          setDismissed(false);
                          gridRef.current?.focus();
                        }}
                        onMouseEnter={() => {
                          setHovered(i);
                          setDismissed(false);
                        }}
                        className={`block size-[0.6875rem] rounded-[0.125rem] ${LEVEL_CLASS[d.level] ?? ""} ${
                          focused && i === active ? "outline-focus outline-2 outline-offset-1" : ""
                        } ${period ? "cursor-pointer" : ""}`}
                      />
                    );
                  })}
                </div>
              ))}
            </div>
            {appearing && (
              <Appearing
                days={cells}
                weeks={weeks}
                scale={rootPx() / BASE}
                grid={gridRef}
                onEnd={showAll}
              />
            )}
          </div>
          {/* What the days open, as their descriptions: the names stay the date and the plays. */}
          <div hidden>
            {[...opens.values()].map((p) => (
              <span key={p.address} id={periodId(p)}>
                {`Opens ${periodTitle(p)}`}
              </span>
            ))}
          </div>
          {tip && shown !== null && <Tip day={tip} anchorId={cellId(shown)} />}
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
  const { weeks } = useWeeks(measured);
  return (
    <Card title="Activity" headingId={`${id}-heading`} geometry="heatmap" dense>
      <div ref={measured} className="@container">
        <div className="mx-auto flex w-max gap-2">
          <div className="w-6" />
          <Skeleton
            name="heatmap-grid"
            className="h-[5.9375rem] rounded-sm"
            style={{ width: rem(weeks * CELL - 3) }}
          />
        </div>
        <div className={FOOTER} />
      </div>
    </Card>
  );
}
