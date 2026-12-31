import { partsText, type Part } from "../../format";
import { formatDay } from "../../timeframes";
import { parsePeriod, periodTitle } from "./periods";

// dateText is a date as exactly as the viewer may know it (RewindDate, ADR-0034): "14 Mar 2025", "Week 11, 2025" or "March 2025";
// null when nothing may be known.
export function dateText(date: string | null): string | null {
  if (date === null) return null;
  const period = parsePeriod(date);
  return period ? periodTitle(period) : formatDay(date);
}

// percent is a part of 1 in whole percent; one that would round to nothing or to all of it is "under 1%" or "over 99%".
export function percent(part: number): string {
  return partsText(percentParts(part));
}

export function percentParts(part: number): Part[] {
  const n = Math.round(part * 100);
  if (n === 0 && part > 0) return ["under 1%"];
  return n === 100 && part < 1 ? ["over 99%"] : [n, "%"];
}

// lengthParts is a length of time as "17 h 4 min", "42 min"; 0 where no listen says how long it is.
export function lengthParts(seconds: number): Part[] {
  const minutes = seconds === 0 ? 0 : Math.max(1, Math.round(seconds / 60));
  const [h, min] = [Math.floor(minutes / 60), minutes % 60];
  if (h === 0) return [min, " min"];
  return min === 0 ? [h, " h"] : [h, " h ", min, " min"];
}
