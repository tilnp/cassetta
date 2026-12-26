import { formatDay } from "../../timeframes";
import { parsePeriod, periodTitle } from "./periods";

// dateText is a date as exactly as the viewer may know it (RewindDate, ADR-0034): "14 Mar 2025", "Week 11, 2025" or "March 2025";
// null when nothing may be known.
export function dateText(date: string | null): string | null {
  if (date === null) return null;
  const period = parsePeriod(date);
  return period ? periodTitle(period) : formatDay(date);
}

// percent is a part of 1 in whole percent; a small one that rounds to nothing is "under 1%".
export function percent(part: number): string {
  const n = Math.round(part * 100);
  return n === 0 && part > 0 ? "under 1%" : `${String(n)}%`;
}
