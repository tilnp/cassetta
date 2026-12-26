import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { formatDay } from "../../../timeframes";
import { plays } from "../../home/TopList";
import { RewindCard, type Room } from "../Collage";

// TopDays are the three days with the most plays, with their weekday where it has room, and the longest run of days with a listen.
export function TopDays({ topDays, room }: { topDays: Schemas["RewindTopDays"]; room: Room }) {
  const { days, streak } = topDays;
  const length = `${formatCount(streak.days)} ${streak.days === 1 ? "day" : "days"}`;
  const { first, last } = streak;
  const dates =
    first &&
    last &&
    (first === last ? formatDay(first) : `${formatDay(first)} – ${formatDay(last)}`);
  return (
    <RewindCard title="Top days">
      <div className={`flex min-h-0 flex-1 ${room.wide ? "gap-8" : "flex-col justify-between"}`}>
        <ol className={`flex flex-col ${room.wide ? "flex-1 justify-evenly" : ""}`}>
          {days.map((d) => (
            <li key={d.date} className="flex justify-between gap-3 text-sm leading-6">
              <span data-whole className="truncate font-medium">
                {formatDay(d.date, room.inner >= 13)}
              </span>
              <span className="shrink-0 text-[0.8125rem]">{plays(d.plays)}</span>
            </li>
          ))}
        </ol>
        {room.wide ? (
          <div className="flex min-w-0 flex-1 flex-col justify-center">
            <p className="text-2xl leading-8 font-semibold tracking-tight">{length}</p>
            <p className="text-sm font-medium">Longest streak</p>
            <p className="text-muted truncate text-[0.8125rem]" title={dates ?? undefined}>
              {dates}
            </p>
          </div>
        ) : (
          <p className="border-border flex justify-between gap-3 border-t pt-1.5 text-sm leading-6">
            <span className="text-muted truncate">Longest streak</span>
            <span className="shrink-0 text-[0.8125rem]">{length}</span>
          </p>
        )}
      </div>
    </RewindCard>
  );
}
