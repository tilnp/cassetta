import type { CSSProperties } from "react";

import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { Count } from "../../../motion/Count";
import { ListeningTime } from "../../home/StatsBlock";
import { RewindCard } from "../Collage";
import { fit } from "../fit";
import { parsePeriod, periodTitle } from "../periods";

type Main = Schemas["RewindMain"];
type Counted = Exclude<keyof Main, "change">;

// formatChange is a change in percent with its sign: "+12%", "−3%", "0%".
export function formatChange(percent: number): string {
  const sign = percent > 0 ? "+" : percent < 0 ? "−" : "";
  return `${sign}${formatCount(Math.abs(percent))}%`;
}

// A number's size is --size, or what its cell has room for.
const LARGE =
  "leading-[1.3334] font-bold tracking-tight @xs/numbers:leading-[1.2] @md/numbers:leading-none";
const SMALL = "leading-[1.4] font-semibold tracking-tight @md/numbers:leading-[1.3334]";
const LARGE_SIZE = "[--size:1.5rem] @xs/numbers:[--size:1.875rem] @md/numbers:[--size:3rem]";
const SMALL_SIZE = "[--size:1.25rem] @md/numbers:[--size:1.5rem]";
const sized = (figure: string): CSSProperties => fit(figure, "var(--size)");

// MainCard is the period's numbers (ADR-0033): plays and listening time large, then the days active and what was played, each with
// its change against the previous period where there is one to compare with.
export function MainCard({ main }: { main: Main }) {
  const { change } = main;
  const against = change && parsePeriod(change.with);
  const compared =
    against && `Compared with ${change.sameDays ? "the same days of " : ""}${periodTitle(against)}`;

  const stat = (key: Counted, label: string, large = false) => {
    const percent = change?.[key] ?? null;
    return (
      <div
        className={`@container flex min-w-0 flex-col ${large ? `@md/numbers:col-span-2 ${LARGE_SIZE}` : SMALL_SIZE}`}
      >
        <dt className={`text-muted text-sm ${key === "durationMs" ? "sr-only" : ""}`}>{label}</dt>
        {key === "durationMs" ? (
          <dd className="order-first">
            <ListeningTime ms={main.durationMs} figure={LARGE} sized={sized} />
          </dd>
        ) : (
          <Count
            as="dd"
            data-figure
            value={main[key]}
            className={`order-first ${large ? LARGE : SMALL}`}
            style={sized(formatCount(main[key]))}
          />
        )}
        {percent !== null && (
          <dd data-change={key} className="text-[0.8125rem] font-medium">
            {formatChange(percent)}
          </dd>
        )}
      </div>
    );
  };

  return (
    <RewindCard title="In numbers">
      <div className="@container/numbers flex flex-1 flex-col justify-between gap-2">
        <dl className="grid flex-1 grid-cols-2 content-evenly gap-x-4 gap-y-3 @md/numbers:grid-cols-4">
          {stat("plays", main.plays === 1 ? "Play" : "Plays", true)}
          {stat("durationMs", "Listening time", true)}
          {stat("daysActive", main.daysActive === 1 ? "Day active" : "Days active")}
          {stat("artists", main.artists === 1 ? "Artist" : "Artists")}
          {stat("releases", main.releases === 1 ? "Album" : "Albums")}
          {stat("tracks", main.tracks === 1 ? "Track" : "Tracks")}
        </dl>
        {compared && <p className="text-muted text-[0.8125rem]">{compared}</p>}
      </div>
    </RewindCard>
  );
}
