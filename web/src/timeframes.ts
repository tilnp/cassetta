import type { Schemas } from "./api/client";

export type TimeframeKind = Schemas["TimeframeKind"];
type Viewer = Schemas["Viewer"];

// Every kind in the API's order (TimeframeKind in docs/api/openapi.yaml), with its label.
export const TIMEFRAME_KINDS: readonly (readonly [TimeframeKind, string])[] = [
  ["last-24-hours", "Last 24 hours"],
  ["last-7-days", "Last 7 days"],
  ["last-30-days", "Last 30 days"],
  ["last-365-days", "Last 365 days"],
  ["day", "Any day"],
  ["week", "Any week"],
  ["month", "Any month"],
  ["year", "Any year"],
  ["custom", "Custom range"],
  ["all-time", "All time"],
];

export type AnchoredKind = "day" | "week" | "month" | "year";

// A timeframe as the address and the API name it (ADR-0014): a rolling preset or all time, an anchored calendar
// period, or a custom range of days (both included).
export type Timeframe =
  | { kind: "last-24-hours" | "last-7-days" | "last-30-days" | "last-365-days" | "all-time" }
  | { kind: AnchoredKind; anchor: string }
  | { kind: "custom"; from: string; to: string };

export type Anchored = Extract<Timeframe, { anchor: string }>;
export type CustomRange = Extract<Timeframe, { kind: "custom" }>;

export function isAnchored(kind: TimeframeKind): kind is AnchoredKind {
  return kind === "day" || kind === "week" || kind === "month" || kind === "year";
}

// Dates are local days of the configured zone as "YYYY-MM-DD"; the arithmetic runs on UTC midnights, where every day
// has 24 hours.
const DAY = 86_400_000;

function utc(date: string): Date {
  return new Date(`${date}T00:00:00Z`);
}

function pad(n: number, width = 2): string {
  return String(n).padStart(width, "0");
}

function dateOf(d: Date): string {
  return `${pad(d.getUTCFullYear(), 4)}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

function validDate(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s) || s < "0001-01-01") return false;
  const d = utc(s);
  return !Number.isNaN(d.getTime()) && dateOf(d) === s;
}

function validMonth(s: string): boolean {
  return /^\d{4}-\d{2}$/.test(s) && validDate(`${s}-01`);
}

function validYear(s: string): boolean {
  return /^\d{4}$/.test(s) && s !== "0000";
}

function lastDayOfMonth(month: string): string {
  const [y, m] = month.split("-").map(Number) as [number, number];
  const d = new Date(0);
  d.setUTCFullYear(y, m, 0); // day 0 of the next month
  return dateOf(d);
}

// mondayOfWeek1 is the Monday of the ISO year's week 1, the week holding its first Thursday (January 4th).
function mondayOfWeek1(year: number): Date {
  const jan4 = new Date(0);
  jan4.setUTCFullYear(year, 0, 4);
  const weekday = (jan4.getUTCDay() + 6) % 7; // Monday 0
  return new Date(jan4.getTime() - weekday * DAY);
}

// isoWeek names the ISO week (Monday first, week 1 holds the first Thursday) of a day: "2026-W50".
export function isoWeek(date: string): string {
  const d = utc(date);
  const thursday = new Date(d.getTime() + (3 - ((d.getUTCDay() + 6) % 7)) * DAY);
  const year = thursday.getUTCFullYear();
  const week = Math.floor((thursday.getTime() - mondayOfWeek1(year).getTime()) / (7 * DAY)) + 1;
  return `${pad(year, 4)}-W${pad(week)}`;
}

function weekMonday(anchor: string): Date {
  const [y, w] = anchor.split("-W").map(Number) as [number, number];
  return new Date(mondayOfWeek1(y).getTime() + (w - 1) * 7 * DAY);
}

function validWeek(s: string): boolean {
  if (!/^\d{4}-W\d{2}$/.test(s) || s.startsWith("0000")) return false;
  const w = Number(s.slice(6));
  return w >= 1 && isoWeek(dateOf(weekMonday(s))) === s;
}

const validAnchor: Record<AnchoredKind, (s: string) => boolean> = {
  day: validDate,
  week: validWeek,
  month: validMonth,
  year: validYear,
};

// isValidAnchor: the anchor names a period of the kind (the API's format, ADR-0014; years 0001 to 9999).
export function isValidAnchor(kind: AnchoredKind, anchor: string): boolean {
  return validAnchor[kind](anchor);
}

// currentAnchor is the anchored period that holds today.
export function currentAnchor(kind: AnchoredKind, today: string): string {
  switch (kind) {
    case "day":
      return today;
    case "week":
      return isoWeek(today);
    case "month":
      return today.slice(0, 7);
    case "year":
      return today.slice(0, 4);
  }
}

// monthRange is the custom range of whole calendar months from one month ("2025-03") to another, both included.
export function monthRange(fromMonth: string, toMonth: string): { from: string; to: string } {
  return { from: `${fromMonth}-01`, to: lastDayOfMonth(toMonth) };
}

function wholeMonths(from: string, to: string): boolean {
  return from.endsWith("-01") && to === lastDayOfMonth(to.slice(0, 7));
}

function make(kind: TimeframeKind, today: string): Timeframe {
  if (isAnchored(kind)) return { kind, anchor: currentAnchor(kind, today) };
  if (kind === "custom") return { kind, ...monthRange(today.slice(0, 7), today.slice(0, 7)) };
  return { kind };
}

// defaultTimeframe is what the overview shows without a timeframe in its address (docs/design.md): the current month,
// else the current year, else all time, else the viewer's first kind; null when the viewer may use none.
export function defaultTimeframe(viewer: Viewer): Timeframe | null {
  const kinds = viewer.timeframes;
  const kind = (["month", "year", "all-time"] as const).find((k) => kinds.includes(k)) ?? kinds[0];
  return kind === undefined ? null : make(kind, viewer.today);
}

// parseTimeframe reads the address's timeframe; one the viewer may not use, or that doesn't parse, is the default
// (the server would refuse it anyway). An anchored kind without an anchor is its current period, a custom range
// without its days this month.
export function parseTimeframe(params: URLSearchParams, viewer: Viewer): Timeframe | null {
  const kind = params.get("timeframe") as TimeframeKind | null;
  const fallback = defaultTimeframe(viewer);
  if (kind === null || !viewer.timeframes.includes(kind)) return fallback;
  if (isAnchored(kind)) {
    const anchor = params.get("anchor");
    if (anchor === null) return make(kind, viewer.today);
    return validAnchor[kind](anchor) ? { kind, anchor } : fallback;
  }
  if (kind === "custom") {
    if (!params.has("from") && !params.has("to")) return make(kind, viewer.today);
    const from = params.get("from") ?? "";
    const to = params.get("to") ?? "";
    if (!validDate(from) || !validDate(to) || to < from) return fallback;
    if (viewer.customRangeWholeMonths && !wholeMonths(from, to)) return fallback;
    return { kind, from, to };
  }
  return { kind };
}

// PickerRow is the row the picker shows under its kinds: the stepper for an anchored kind, the custom row, or none.
export type PickerRow = "stepper" | "custom" | null;

// pickerRowInAddress guesses, before the viewer loads, which row the picker will show: from the address's kind, or for
// a kind it can't keep, the default's (the current month for whoever may use it, which is anchored).
export function pickerRowInAddress(params: URLSearchParams): PickerRow {
  const kind = params.get("timeframe");
  const known = TIMEFRAME_KINDS.find(([k]) => k === kind)?.[0];
  if (!known || isAnchored(known)) return "stepper";
  return known === "custom" ? "custom" : null;
}

// step moves an anchored timeframe by one period (never before year 1); other kinds stay.
export function step(tf: Timeframe, delta: 1 | -1): Timeframe {
  if (!("anchor" in tf)) return tf;
  let anchor: string;
  switch (tf.kind) {
    case "day":
      anchor = dateOf(new Date(utc(tf.anchor).getTime() + delta * DAY));
      break;
    case "week":
      anchor = isoWeek(dateOf(new Date(weekMonday(tf.anchor).getTime() + delta * 7 * DAY)));
      break;
    case "month": {
      const [y, m] = tf.anchor.split("-").map(Number) as [number, number];
      const i = y * 12 + (m - 1) + delta;
      anchor = `${pad(Math.floor(i / 12), 4)}-${pad((i % 12) + 1)}`;
      break;
    }
    case "year":
      anchor = pad(Number(tf.anchor) + delta, 4);
  }
  return validAnchor[tf.kind](anchor) ? { kind: tf.kind, anchor } : tf;
}

// canStepNext: next stops at the period that holds today (nothing after it has plays to show).
export function canStepNext(tf: Timeframe, today: string): boolean {
  if (!("anchor" in tf)) return false;
  const current = currentAnchor(tf.kind, today);
  return tf.anchor < current;
}

const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];
const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

// formatDay is a day as "13 Dec 2026", with its weekday first when asked: "Sun, 13 Dec 2026".
export function formatDay(date: string, weekday = false): string {
  const d = utc(date);
  const text = `${String(d.getUTCDate())} ${(MONTHS[d.getUTCMonth()] ?? "").slice(0, 3)} ${String(d.getUTCFullYear())}`;
  return weekday ? `${WEEKDAYS[d.getUTCDay()] ?? ""}, ${text}` : text;
}

export function formatMonth(month: string): string {
  const [y, m] = month.split("-").map(Number) as [number, number];
  return `${MONTHS[m - 1] ?? ""} ${String(y)}`;
}

const PRESET_LABELS: Record<string, string> = {
  "last-24-hours": "Last 24 hours",
  "last-7-days": "Last 7 days",
  "last-30-days": "Last 30 days",
  "last-365-days": "Last 365 days",
  "all-time": "All time",
};

// timeframeLabel names the period a timeframe covers.
export function timeframeLabel(tf: Timeframe): string {
  switch (tf.kind) {
    case "day":
      return formatDay(tf.anchor, true);
    case "week":
      return `Week ${String(Number(tf.anchor.slice(6)))}, ${String(Number(tf.anchor.slice(0, 4)))}`;
    case "month":
      return formatMonth(tf.anchor);
    case "year":
      return String(Number(tf.anchor));
    case "custom":
      return `${formatDay(tf.from)} – ${formatDay(tf.to)}`;
    default:
      return PRESET_LABELS[tf.kind] ?? tf.kind;
  }
}

// apiQuery is a timeframe as the stats operations' query parameters.
export function apiQuery(tf: Timeframe): {
  timeframe: TimeframeKind;
  anchor?: string;
  from?: string;
  to?: string;
} {
  if ("anchor" in tf) return { timeframe: tf.kind, anchor: tf.anchor };
  if (tf.kind === "custom") return { timeframe: tf.kind, from: tf.from, to: tf.to };
  return { timeframe: tf.kind };
}

// timeframeSearch is a timeframe as the address's query string (without "?").
export function timeframeSearch(tf: Timeframe): string {
  return new URLSearchParams(apiQuery(tf)).toString();
}
