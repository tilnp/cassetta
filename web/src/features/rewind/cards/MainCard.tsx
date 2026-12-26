import type { ReactNode } from "react";

import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { ListeningTime } from "../../home/StatsBlock";
import { RewindCard } from "../Collage";
import { parsePeriod, periodTitle } from "../periods";

type Main = Schemas["RewindMain"];
type Counted = Exclude<keyof Main, "change">;

// formatChange is a change in percent with its sign: "+12%", "−3%", "0%".
export function formatChange(percent: number): string {
  const sign = percent > 0 ? "+" : percent < 0 ? "−" : "";
  return `${sign}${formatCount(Math.abs(percent))}%`;
}

const LARGE = "text-2xl font-bold tracking-tight @xs:text-3xl @md:text-5xl";
const SMALL = "text-xl font-semibold tracking-tight @md:text-2xl";

// MainCard is the period's numbers (ADR-0033): plays and listening time large, then the days active and what was played, each with
// its change against the previous period where there is one to compare with.
export function MainCard({ main }: { main: Main }) {
  const { change } = main;
  const against = change && parsePeriod(change.with);

  const stat = (key: Counted, label: string, figure: ReactNode, large = false) => {
    const percent = change?.[key] ?? null;
    return (
      <div className="flex min-w-0 flex-col">
        <dt className={`text-muted text-sm ${key === "durationMs" ? "sr-only" : ""}`}>{label}</dt>
        <dd className={`order-first ${key === "durationMs" ? "" : large ? LARGE : SMALL}`}>
          {figure}
        </dd>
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
      <div className="@container flex flex-1 flex-col justify-between gap-2">
        <dl className="grid flex-1 grid-cols-2 content-evenly gap-x-4 gap-y-3 @md:grid-cols-4">
          <div className="contents @md:col-span-4 @md:grid @md:grid-cols-2 @md:gap-x-4">
            {stat("plays", main.plays === 1 ? "Play" : "Plays", formatCount(main.plays), true)}
            {stat(
              "durationMs",
              "Listening time",
              <ListeningTime ms={main.durationMs} figure={LARGE} />,
            )}
          </div>
          {stat(
            "daysActive",
            main.daysActive === 1 ? "Day active" : "Days active",
            formatCount(main.daysActive),
          )}
          {stat("artists", main.artists === 1 ? "Artist" : "Artists", formatCount(main.artists))}
          {stat("releases", main.releases === 1 ? "Album" : "Albums", formatCount(main.releases))}
          {stat("tracks", main.tracks === 1 ? "Track" : "Tracks", formatCount(main.tracks))}
        </dl>
        {change && against && (
          <p className="text-muted truncate text-[0.8125rem]">
            Compared with {change.sameDays ? "the same days of " : ""}
            {periodTitle(against)}
          </p>
        )}
      </div>
    </RewindCard>
  );
}
