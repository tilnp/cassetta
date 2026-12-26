import type { Schemas } from "../../../api/client";
import { RewindCard } from "../Collage";
import { BarChart } from "./BarChart";

const WEEKDAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

const hour = (h: number) => `${String(h % 24).padStart(2, "0")}:00`;

// Clock is the plays per hour of the day, from midnight.
export function Clock({ clock }: { clock: Schemas["RewindClock"] }) {
  return (
    <RewindCard title="Listening clock">
      <BarChart
        label="Plays by hour"
        peak={clock.peak}
        bars={clock.hours.map((plays, h) => ({
          key: String(h),
          name: `${hour(h)} – ${hour(h + 1)}`,
          tick: h % 6 === 0 ? hour(h).slice(0, 2) : "",
          plays,
        }))}
      />
    </RewindCard>
  );
}

// Weekdays is the plays per day of the week, from Monday.
export function Weekdays({ weekdays }: { weekdays: Schemas["RewindWeekdays"] }) {
  return (
    <RewindCard title="Weekdays">
      <BarChart
        label="Plays by weekday"
        peak={weekdays.peak}
        bars={weekdays.days.map((plays, d) => {
          const name = WEEKDAYS[d] ?? "";
          return { key: name, name, tick: name.slice(0, 3), plays };
        })}
      />
    </RewindCard>
  );
}
