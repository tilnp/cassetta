import type { Schemas } from "../../../api/client";
import { formatDay, utc } from "../../../timeframes";
import { RewindCard } from "../Collage";
import { parsePeriod, periodTitle } from "../periods";
import { BarChart, every, type Bar } from "./BarChart";
import { creditOf } from "./TopCard";

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

function barOf(b: Schemas["RewindBar"], i: number, n: number): Bar {
  const period = parsePeriod(b.of);
  const bar = { key: b.of, plays: b.plays };
  if (!period) {
    // A day: a week's by their names, a month's by the day of every week.
    const tick =
      n <= 7 ? (WEEKDAYS[utc(b.of).getUTCDay()] ?? "") : i % 7 === 0 ? String(i + 1) : "";
    return { ...bar, name: formatDay(b.of, true), tick };
  }
  const title = periodTitle(period);
  if (period.kind === "month") {
    const detail = b.track ? `${b.track.name}, ${creditOf(b.track)}` : undefined;
    return { ...bar, name: title, tick: title.slice(0, 3), detail };
  }
  return { ...bar, name: title, tick: i % every(n) === 0 ? title : "" };
}

// Breakdown is the plays per day of a week or a month, per month of a year, each with its most played track, or per year.
export function Breakdown({ breakdown }: { breakdown: Schemas["RewindBreakdown"] }) {
  const { by, bars } = breakdown;
  const title = `Plays by ${by}`;
  const most = Math.max(...bars.map((b) => b.plays));
  return (
    <RewindCard title={title}>
      <BarChart
        label={title}
        bars={bars.map((b, i) => barOf(b, i, bars.length))}
        peak={bars.findIndex((b) => b.plays === most)}
      />
    </RewindCard>
  );
}
