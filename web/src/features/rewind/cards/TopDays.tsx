import type { Schemas } from "../../../api/client";
import { Counts } from "../../../motion/Count";
import { formatDay } from "../../../timeframes";
import { plays } from "../../home/TopList";
import { RewindCard, type Room } from "../Collage";
import { ems, fits } from "../fit";

// TopDays are the three days with the most plays, with their weekday where it has room, and the longest run of days with a listen.
export function TopDays({ topDays, room }: { topDays: Schemas["RewindTopDays"]; room: Room }) {
  const { days, streak } = topDays;
  const length = <Counts parts={[streak.days, streak.days === 1 ? " day" : " days"]} />;
  const { first, last } = streak;
  const column = room.wide ? (room.inner - 2) / 2 : room.inner;
  const weekday = days.every((d) =>
    fits(formatDay(d.date, true), 0.875, column - 0.75 - ems(plays(d.plays), "regular") * 0.8125),
  );
  const dates =
    first &&
    last &&
    (first === last ? formatDay(first) : `${formatDay(first)} – ${formatDay(last)}`);
  return (
    <RewindCard title="Top days">
      <div className={`flex min-h-0 flex-1 ${room.wide ? "gap-8" : "flex-col justify-between"}`}>
        <ol className={`flex flex-col ${room.wide ? "flex-1 justify-evenly" : ""}`}>
          {days.map((d) => (
            <li key={d.date} className="flex flex-wrap justify-between gap-x-3 text-sm leading-6">
              <span data-whole className="font-medium">
                {formatDay(d.date, weekday)}
              </span>
              <span className="shrink-0 text-[0.8125rem]">{plays(d.plays)}</span>
            </li>
          ))}
        </ol>
        {room.wide ? (
          <div className="flex min-w-0 flex-1 flex-col justify-center">
            <p className="text-2xl leading-8 font-semibold tracking-tight">{length}</p>
            <p className="text-sm font-medium">Longest streak</p>
            <p data-whole className="text-muted text-[0.8125rem]">
              {dates}
            </p>
          </div>
        ) : (
          <p className="border-border flex flex-wrap justify-between gap-x-3 border-t pt-1.5 text-sm leading-5">
            <span className="text-muted">Longest streak</span>
            <span className="shrink-0 text-[0.8125rem]">{length}</span>
          </p>
        )}
      </div>
    </RewindCard>
  );
}
