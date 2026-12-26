import type { Schemas } from "../../api/client";
import { dateOf, isValidDate, MONTHS, utc } from "../../timeframes";

export type RewindKind = Schemas["RewindKind"];
export type Offer = Schemas["RewindOffer"];

// A period of Rewind (ADR-0033) as its address names it: 2025, 2025-03, 2025-W14 or all, with its first and last local day.
export interface Period {
  address: string;
  kind: RewindKind;
  first: string | null;
  last: string | null;
}

const ALL_TIME: Period = { address: "all", kind: "all-time", first: null, last: null };

const DAY = 86_400_000;

// plus is the day n days after another.
function plus(day: string, n: number): string {
  return dateOf(new Date(utc(day).getTime() + n * DAY));
}

// thursday is the Thursday of a day's ISO week, which decides the week's month and year.
function thursday(day: string): string {
  return plus(day, 3 - ((utc(day).getUTCDay() + 6) % 7));
}

const two = (n: number) => String(n).padStart(2, "0");

// periodOf is the period of a kind that a day lies in.
export function periodOf(kind: RewindKind, day: string): Period {
  const year = day.slice(0, 4);
  switch (kind) {
    case "all-time":
      return ALL_TIME;
    case "year":
      return { address: year, kind, first: `${year}-01-01`, last: `${year}-12-31` };
    case "month": {
      const address = day.slice(0, 7);
      const next = plus(`${address}-28`, 4); // a day of the next month
      return { address, kind, first: `${address}-01`, last: plus(`${next.slice(0, 7)}-01`, -1) };
    }
    case "week": {
      const th = thursday(day);
      const start = utc(`${th.slice(0, 4)}-01-01`).getTime();
      const week = 1 + Math.floor((utc(th).getTime() - start) / (7 * DAY));
      const address = `${th.slice(0, 4)}-W${two(week)}`;
      return { address, kind, first: plus(th, -3), last: plus(th, 3) };
    }
  }
}

// parsePeriod reads an address as the server does: years 0001 to 9999 whose days all are; null for anything else.
export function parsePeriod(address: string): Period | null {
  if (address === "all") return ALL_TIME;
  const week = /^(\d{4})-W(\d{2})$/.exec(address);
  let period: Period | null = null;
  if (week) {
    const jan4 = `${week[1] ?? ""}-01-04`; // always in week 1
    if (!isValidDate(jan4)) return null;
    period = periodOf("week", plus(jan4, 7 * (Number(week[2]) - 1)));
  } else if (/^\d{4}$/.test(address)) {
    period = isValidDate(`${address}-01-01`) ? periodOf("year", `${address}-01-01`) : null;
  } else if (/^\d{4}-\d{2}$/.test(address)) {
    period = isValidDate(`${address}-01`) ? periodOf("month", `${address}-01`) : null;
  }
  // A week that its year doesn't have is another one's; one that ends in the year 10000 has no last day.
  return period?.address === address && isValidDate(period.last ?? "") ? period : null;
}

// periodTitle names a period: "2025", "March 2025", "Week 14, 2025", "All time".
export function periodTitle(p: Period): string {
  const year = p.address.slice(0, 4);
  switch (p.kind) {
    case "all-time":
      return "All time";
    case "year":
      return year;
    case "month":
      return `${MONTHS[Number(p.address.slice(5)) - 1] ?? ""} ${year}`;
    case "week":
      return `Week ${String(Number(p.address.slice(6)))}, ${year}`;
  }
}

// periodRange is a week's days, "31 Mar – 6 Apr", with their years across New Year; null for the other kinds, whose title says it.
export function periodRange(p: Period): string | null {
  if (p.kind !== "week" || !p.first || !p.last) return null;
  const [from, to] = [utc(p.first), utc(p.last)];
  const month = (d: Date) => (MONTHS[d.getUTCMonth()] ?? "").slice(0, 3);
  const end = `${String(to.getUTCDate())} ${month(to)}`;
  const start = String(from.getUTCDate());
  if (from.getUTCFullYear() !== to.getUTCFullYear()) {
    return `${start} ${month(from)} ${String(from.getUTCFullYear())} – ${end} ${String(to.getUTCFullYear())}`;
  }
  return month(from) === month(to) ? `${start} – ${end}` : `${start} ${month(from)} – ${end}`;
}

// weeksByMonth are an ISO year's weeks, each under the month of its Thursday (0 is January).
export function weeksByMonth(year: string): Period[][] {
  const months: Period[][] = MONTHS.map(() => []);
  let week = periodOf("week", `${year}-01-04`); // always in week 1
  while (week.first && week.last && week.address.startsWith(year)) {
    months[Number(thursday(week.first).slice(5, 7)) - 1]?.push(week);
    week = periodOf("week", plus(week.last, 1));
  }
  return months;
}

// Addresses of one kind sort as their periods do: every number has a fixed width.

const offerOf = (kind: RewindKind, offers: readonly Offer[]) => offers.find((o) => o.kind === kind);

// status says whether the viewer may open a period: open, upcoming (it opens later, ADR-0033), or closed.
export function status(p: Period, offers: readonly Offer[]): "open" | "upcoming" | "closed" {
  const offer = offerOf(p.kind, offers);
  if (!offer) return "closed";
  if (offer.upcoming?.address === p.address) return "upcoming";
  return offer.from <= p.address && p.address <= offer.to ? "open" : "closed";
}

// heard says whether an offered period has listens.
export function heard(address: string, offer: Offer): boolean {
  return offer.heard.includes(address);
}

// nearest are the closest periods with listens before and after another, whether that one is offered or not.
export function nearest(address: string, offer: Offer): { earlier?: string; later?: string } {
  const earlier = offer.heard.find((h) => h < address); // the latest first
  const later = offer.heard.findLast((h) => h > address);
  return { ...(earlier && { earlier }), ...(later && { later }) };
}

// periodOfDay is the Rewind a day of the heatmap opens: its week, or its month where the viewer may not open weeks (that far back);
// a running one too, whose page says when it opens; null without access.
export function periodOfDay(day: string, offers: readonly Offer[]): Period | null {
  const weeks = offerOf("week", offers);
  const week = periodOf("week", day);
  const period = weeks && week.address >= weeks.from ? week : periodOf("month", day);
  return status(period, offers) === "closed" ? null : period;
}

// step is the period before (-1) or after (1) another, from the first one the viewer may open to the upcoming one; null at the
// ends. From a period outside them the step back in leads to the nearest end.
export function step(p: Period, by: -1 | 1, offers: readonly Offer[]): Period | null {
  const offer = offerOf(p.kind, offers);
  if (!offer || !p.first || !p.last) return null;
  const end = offer.upcoming?.address ?? offer.to;
  if (by < 0) {
    if (p.address <= offer.from) return null;
    return p.address > end ? parsePeriod(end) : periodOf(p.kind, plus(p.first, -1));
  }
  if (p.address >= end) return null;
  return p.address < offer.from ? parsePeriod(offer.from) : periodOf(p.kind, plus(p.last, 1));
}

// switchKind keeps the context when the viewer chooses another kind: a year leads to its December and its last week, a month to its
// year and its last week, a week to the month and the year of its Thursday; all time to the newest period. A week belongs to the
// month its Thursday is in. The result is moved to what the viewer may open.
export function switchKind(p: Period, offer: Offer): Period {
  const newest = parsePeriod(offer.to) ?? ALL_TIME;
  if (!p.first || !p.last) return newest;
  let day = p.last;
  if (p.kind === "week") day = thursday(p.first);
  else if (offer.kind === "week") {
    const th = thursday(p.last);
    day = th > p.last ? plus(th, -7) : th;
  }
  const { address } = periodOf(offer.kind, day);
  if (address >= offer.to) return newest;
  return parsePeriod(address < offer.from ? offer.from : address) ?? newest;
}

const LANDING: readonly RewindKind[] = ["year", "month", "week", "all-time"];

// landing is the address Rewind opens on (ADR-0033): the newest available period of the first kind the viewer may open; null
// without one.
export function landing(offers: readonly Offer[]): string | null {
  for (const kind of LANDING) {
    const offer = offerOf(kind, offers);
    if (offer) return offer.to;
  }
  return null;
}

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

// dayAndMonth is a day without its year, "25 December".
export function dayAndMonth(day: string): string {
  const d = utc(day);
  return `${String(d.getUTCDate())} ${MONTHS[d.getUTCMonth()] ?? ""}`;
}

// upcomingText says when an upcoming period opens.
export function upcomingText(u: Schemas["RewindUpcoming"]): string {
  const on = utc(u.availableOn);
  const day = dayAndMonth(u.availableOn);
  const p = parsePeriod(u.address);
  switch (p?.kind) {
    case "week":
      return `This week's Rewind is available on ${WEEKDAYS[on.getUTCDay()] ?? ""}, ${day}.`;
    case "month":
      return `${MONTHS[Number(u.address.slice(5)) - 1] ?? ""}'s Rewind is available on ${day}.`;
    default:
      return `Your ${u.address} Rewind opens on ${day}.`;
  }
}
