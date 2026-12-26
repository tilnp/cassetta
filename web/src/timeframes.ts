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

// The overview's kinds in the picker's order (docs/design.md, ADR-0014 amendment 2026-12-14): the rolling windows,
// labelled simply, then all time and a custom range; each with its segment label and its full name. The calendar
// kinds are Rewind's.
export const OVERVIEW_KINDS: readonly (readonly [TimeframeKind, string, string])[] = [
  ["last-24-hours", "Day", "Last 24 hours"],
  ["last-7-days", "Week", "Last 7 days"],
  ["last-30-days", "Month", "Last 30 days"],
  ["last-365-days", "Year", "Last 365 days"],
  ["all-time", "All", "All time"],
  ["custom", "Custom", "Custom range"],
];

// overviewKinds are the overview's kinds the viewer may use, in the picker's order.
export function overviewKinds(viewer: Viewer): (readonly [TimeframeKind, string, string])[] {
  return OVERVIEW_KINDS.filter(([k]) => viewer.timeframes.includes(k));
}

// A timeframe of the overview as the address and the API name it (ADR-0014): a rolling window or all time, or a
// custom range of days (both included).
export type Timeframe =
  | { kind: "last-24-hours" | "last-7-days" | "last-30-days" | "last-365-days" | "all-time" }
  | { kind: "custom"; from: string; to: string };

export type CustomRange = Extract<Timeframe, { kind: "custom" }>;

// Dates are local days of the configured zone as "YYYY-MM-DD", read as UTC midnights.
export function utc(date: string): Date {
  return new Date(`${date}T00:00:00Z`);
}

function pad(n: number, width = 2): string {
  return String(n).padStart(width, "0");
}

export function dateOf(d: Date): string {
  return `${pad(d.getUTCFullYear(), 4)}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

// isValidDate: a day as "YYYY-MM-DD", years 0001 to 9999.
export function isValidDate(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s) || s < "0001-01-01") return false;
  const d = utc(s);
  return !Number.isNaN(d.getTime()) && dateOf(d) === s;
}

function lastDayOfMonth(month: string): string {
  const [y, m] = month.split("-").map(Number) as [number, number];
  const d = new Date(0);
  d.setUTCFullYear(y, m, 0); // day 0 of the next month
  return dateOf(d);
}

// isValidMonth: a month as "YYYY-MM", years 0001 to 9999.
export function isValidMonth(s: string): boolean {
  return /^\d{4}-\d{2}$/.test(s) && isValidDate(`${s}-01`);
}

// monthRange is the custom range of whole calendar months from one month ("2025-03") to another, both included.
export function monthRange(fromMonth: string, toMonth: string): { from: string; to: string } {
  return { from: `${fromMonth}-01`, to: lastDayOfMonth(toMonth) };
}

function wholeMonths(from: string, to: string): boolean {
  return from.endsWith("-01") && to === lastDayOfMonth(to.slice(0, 7));
}

// make is a kind's timeframe without parameters: for custom, this month.
function make(kind: TimeframeKind, today: string): Timeframe {
  if (kind === "custom") return { kind, ...monthRange(today.slice(0, 7), today.slice(0, 7)) };
  return { kind } as Timeframe; // an overview kind (overviewKinds), never a calendar one
}

// defaultTimeframe is what the overview shows without a timeframe in its address (docs/design.md): Month (the last 30
// days), else Year (the last 365), else all time, else the viewer's first overview kind; null when the viewer may
// use none.
export function defaultTimeframe(viewer: Viewer): Timeframe | null {
  const kinds = overviewKinds(viewer).map(([k]) => k);
  const kind =
    (["last-30-days", "last-365-days", "all-time"] as const).find((k) => kinds.includes(k)) ??
    kinds[0];
  return kind === undefined ? null : make(kind, viewer.today);
}

// parseTimeframe reads the overview address's timeframe; a kind that isn't the overview's (a calendar kind is
// Rewind's), one the viewer may not use, or one that doesn't parse, is the default (the server would refuse it
// anyway). A custom range without its days is this month.
export function parseTimeframe(params: URLSearchParams, viewer: Viewer): Timeframe | null {
  const kind = params.get("timeframe") as TimeframeKind | null;
  const fallback = defaultTimeframe(viewer);
  if (kind === null || !overviewKinds(viewer).some(([k]) => k === kind)) return fallback;
  if (kind === "custom") {
    if (!params.has("from") && !params.has("to")) return make(kind, viewer.today);
    const from = params.get("from") ?? "";
    const to = params.get("to") ?? "";
    if (!isValidDate(from) || !isValidDate(to) || to < from) return fallback;
    if (viewer.customRangeWholeMonths && !wholeMonths(from, to)) return fallback;
    return { kind, from, to };
  }
  return make(kind, viewer.today); // a rolling kind or all time: no parameters
}

export const MONTHS = [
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

// timeframeLabel names the period a timeframe covers.
export function timeframeLabel(tf: Timeframe): string {
  if (tf.kind === "custom") return `${formatDay(tf.from)} – ${formatDay(tf.to)}`;
  return OVERVIEW_KINDS.find(([k]) => k === tf.kind)?.[2] ?? tf.kind;
}

// apiQuery is a timeframe as the stats operations' query parameters.
export function apiQuery(tf: Timeframe): {
  timeframe: TimeframeKind;
  from?: string;
  to?: string;
} {
  if (tf.kind === "custom") return { timeframe: tf.kind, from: tf.from, to: tf.to };
  return { timeframe: tf.kind };
}

// timeframeSearch is a timeframe as the address's query string (without "?").
export function timeframeSearch(tf: Timeframe): string {
  return new URLSearchParams(apiQuery(tf)).toString();
}
