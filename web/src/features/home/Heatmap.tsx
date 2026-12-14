import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";

import type { Schemas } from "../../api/client";
import { Card, Skeleton } from "../../components/ui";
import { formatCount } from "../../format";
import { formatDay } from "../../timeframes";

const WEEKS = 53;
const DAY = 86_400_000;
const CELL = 14; // an 11 px cell and its 3 px gap (docs/design.md)
const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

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

// window lays out the last 53 weeks up to today, Monday first: the first column's Monday is 52 weeks before
// today's week's; the days after today are left out.
function layout(days: Schemas["Heatmap"]["days"], today: string) {
  const end = ms(today);
  const start = end - weekday(end) * DAY - (WEEKS - 1) * 7 * DAY;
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

// monthLabels names a column when its Monday starts a new month (the first column always).
function monthLabels(cells: Day[]): { week: number; label: string }[] {
  const out: { week: number; label: string }[] = [];
  let last = -1;
  for (const d of cells) {
    if (d.weekday !== 0 && d.week !== 0) continue;
    const month = Number(d.date.slice(5, 7)) - 1;
    if (month !== last) out.push({ week: d.week, label: MONTHS[month] ?? "" });
    last = month;
  }
  // A label needs about three columns: drop the first when the second follows too closely.
  const second = out[1];
  if (second && second.week < 3) out.shift();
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

// tipPlace puts the tooltip inside the grid's box, which clips it (the scroller): above its day, below one in the top
// two rows; centred on it, but starting at its left edge in the first eight weeks and ending at its right edge in the
// last eight.
// The grid starts 32 px in (the weekday labels) and 20 px down (the month labels).
function tipPlace(day: Day, lastWeek: number): CSSProperties {
  const x = 32 + day.week * CELL;
  const top = day.weekday < 2 ? 20 + (day.weekday + 1) * CELL + 2 : 20 + day.weekday * CELL - 30;
  // Up to about 210 px wide: centred, it would overflow the first five weeks' and the last eight's sides.
  if (day.week < 8) return { left: x, top, transform: "none" };
  if (day.week > lastWeek - 8) return { left: x + 11, top, transform: "translateX(-100%)" };
  return { left: x + 5, top, transform: "translateX(-50%)" };
}

// Heatmap is the activity card (docs/design.md): plays per day of the last 53 weeks in weekday rows, a heat level
// per day. One tab stop: the grid keeps focus and points at the active day (aria-activedescendant), which the
// arrows move (Home and End: its week's Monday and Sunday); the active or hovered day shows in a tooltip, and its
// name carries the date and plays, so colour is never the only cue.
export function Heatmap({ days, today }: { days: Schemas["Heatmap"]["days"]; today: string }) {
  const cells = useMemo(() => layout(days, today), [days, today]);
  const months = useMemo(() => monthLabels(cells), [cells]);
  const [active, setActive] = useState(cells.length - 1);
  // A new today (the viewer refetched past midnight) moves the grid: the active day starts again at today.
  const [todaySeen, setTodaySeen] = useState(today);
  if (todaySeen !== today) {
    setTodaySeen(today);
    setActive(cells.length - 1);
  }
  const [focused, setFocused] = useState(false);
  const [hovered, setHovered] = useState<number | null>(null);
  const id = useId();
  const scroller = useRef<HTMLDivElement>(null);
  const gridRef = useRef<HTMLDivElement>(null);

  // On a narrow screen the grid scrolls sideways; it starts at the newest week.
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollLeft = el.scrollWidth;
  }, []);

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
    // Focus stays on the grid, so the browser doesn't scroll to the day: on a narrow screen, this does.
    document.getElementById(cellId(next))?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }

  const rows = WEEKDAYS.map((_, wd) =>
    cells.map((d, i) => [d, i] as const).filter(([d]) => d.weekday === wd),
  );
  const shown = hovered ?? (focused ? active : null);
  const tip = shown === null ? undefined : cells[shown];
  const cellId = (i: number) => `${id}-day-${String(i)}`;

  return (
    <Card title="Activity" headingId={`${id}-heading`} geometry="heatmap">
      <div ref={scroller} className="overflow-x-auto pb-1">
        <div className="relative w-max">
          <div
            aria-hidden="true"
            className="text-muted relative mb-1 ml-8 h-4 text-[12px] leading-4"
          >
            {months.map((m) => (
              <span key={m.week} className="absolute top-0" style={{ left: m.week * CELL }}>
                {m.label}
              </span>
            ))}
          </div>
          <div className="flex gap-2">
            <div
              aria-hidden="true"
              className="text-muted flex w-6 flex-col gap-[3px] text-[11px] leading-[11px]"
            >
              {WEEKDAYS.map((name, wd) => (
                <span key={name} className="h-[11px]">
                  {wd % 2 === 0 && wd < 6 ? name.slice(0, 3) : ""}
                </span>
              ))}
            </div>
            <div
              ref={gridRef}
              role="grid"
              aria-label="Plays per day, the last 53 weeks"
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
              className="relative flex flex-col gap-[3px] rounded-sm"
            >
              {rows.map((row, wd) => (
                <div role="row" key={WEEKDAYS[wd]} className="flex gap-[3px]">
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
                      className={`block size-[11px] rounded-[2px] ${LEVEL_CLASS[d.level] ?? ""} ${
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
              className="bg-fg text-bg shadow-float pointer-events-none absolute z-10 rounded-md px-2 py-1 text-[12px] whitespace-nowrap"
              style={tipPlace(tip, cells.at(-1)?.week ?? 0)}
            >
              {formatDay(tip.date, true)} · {playsText(tip.plays)}
            </div>
          )}
        </div>
      </div>
      <div
        aria-hidden="true"
        className="text-muted mt-3 flex h-4 items-center justify-end gap-1 text-[12px] leading-4"
      >
        <span className="mr-1">Less</span>
        {LEVEL_CLASS.map((c) => (
          <span key={c} className={`block size-[11px] rounded-[2px] ${c}`} />
        ))}
        <span className="ml-1">More</span>
      </div>
    </Card>
  );
}

// HeatmapSkeleton is the card with a block the grid's size, so nothing moves when the days arrive.
export function HeatmapSkeleton() {
  const id = useId();
  return (
    <Card title="Activity" headingId={`${id}-heading`} geometry="heatmap">
      <div className="overflow-x-auto pb-1">
        <div className="ml-8 h-5" />
        <Skeleton name="heatmap-grid" className="h-[95px] w-[739px] rounded-sm" />
      </div>
      <div className="mt-3 h-[16px]" />
    </Card>
  );
}
