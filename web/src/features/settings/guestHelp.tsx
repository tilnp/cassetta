import { useId, type ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { HelpButton } from "../../components/HelpButton";
import { Heatmap } from "../home/Heatmap";
import { Breakdown } from "../rewind/cards/Breakdown";
import { Clock, Weekdays } from "../rewind/cards/Habits";
import { TopDays } from "../rewind/cards/TopDays";
import { Collage } from "../rewind/Collage";

// The help of the guest-access settings (docs/design.md, Guest access): what a guest sees with the setting on, as the cards
// themselves with made-up numbers.

// Text is an explanation's paragraphs.
function Text({ children }: { children: ReactNode }) {
  return <div className="flex max-w-prose flex-col gap-2 text-sm">{children}</div>;
}

// Example is the cards a setting is about; their numbers are nobody's.
function Example({ children }: { children: ReactNode }) {
  const id = useId();
  return (
    <figure aria-labelledby={id} className="mt-5">
      <figcaption id={id} className="text-muted mb-2 text-[0.8125rem]">
        Example with made-up numbers
      </figcaption>
      {children}
    </figure>
  );
}

// The plays of a March, from the 1st: the cards of single days tell of the same month.
const MARCH = [
  64, 41, 22, 35, 28, 47, 71, 83, 39, 18, 0, 26, 33, 58, 92, 67, 24, 31, 45, 38, 76, 118, 85, 29,
  36, 21, 44, 69, 97, 52, 30,
].map((plays, i) => ({
  date: `2025-03-${String(i + 1).padStart(2, "0")}`,
  plays,
  durationMs: plays * 210_000,
}));

const breakdown: Schemas["RewindBreakdown"] = {
  by: "day",
  bars: MARCH.map(({ date, ...counted }) => ({ of: date, ...counted, track: null })),
};

const topDays: Schemas["RewindTopDays"] = {
  days: [...MARCH].sort((a, b) => b.plays - a.plays).slice(0, 3),
  streak: { days: 20, first: "2025-03-12", last: "2025-03-31" },
};

const clock: Schemas["RewindClock"] = {
  hours: [
    24, 11, 5, 2, 1, 3, 14, 46, 82, 71, 64, 58, 69, 75, 83, 90, 104, 133, 168, 181, 192, 164, 103,
    57,
  ],
  peak: 20,
};

const weekdays: Schemas["RewindWeekdays"] = {
  days: [212, 198, 240, 225, 301, 356, 268],
  peak: 5,
};

export function SingleDaysHelp({ disabled }: { disabled: boolean }) {
  return (
    <HelpButton about="Single days" disabled={disabled}>
      <Text>
        <p>
          Guests see in Rewind how much you listened on each day: the plays per day of a week or a
          month, the days with the most plays and the longest streak. They also read exact dates.
        </p>
        <p>
          Without it, these cards are left out, and a date is only as exact as the Rewinds guests
          may open: a week, a month, or no date at all. Guests may still work out a single day by
          comparing periods.
        </p>
      </Text>
      <Example>
        <Collage
          cards={{
            breakdown: () => <Breakdown breakdown={breakdown} today={null} />,
            topDays: (room) => <TopDays topDays={topDays} room={room} />,
          }}
        />
      </Example>
    </HelpButton>
  );
}

export function ListeningHabitsHelp({ disabled }: { disabled: boolean }) {
  return (
    <HelpButton about="Listening habits" disabled={disabled}>
      <Text>
        <p>
          Guests see in Rewind at which hours of the day and on which weekdays you listen, added up
          over a month, a year or all time.
        </p>
        <p>Without it, both cards are left out.</p>
      </Text>
      <Example>
        <Collage
          cards={{
            clock: () => <Clock clock={clock} />,
            weekdays: () => <Weekdays weekdays={weekdays} />,
          }}
        />
      </Example>
    </HelpButton>
  );
}

const TODAY = "2025-12-28";

// The plays of a bit more than a year, today first: scattered like real ones, and the same every time.
function activity(): Schemas["Heatmap"]["days"] {
  let x = 9; // gives a current streak of 5 days
  return Array.from({ length: 371 }, (_, i) => {
    x = (x * 48271) % 2147483647;
    const plays = x % 100 < 14 ? 0 : x % 100;
    const date = new Date(Date.parse(TODAY) - i * 86_400_000).toISOString().slice(0, 10);
    return { date, plays, durationMs: plays * 210_000 };
  });
}

const DAYS = activity();

export function HeatmapHelp({ disabled }: { disabled: boolean }) {
  return (
    <HelpButton about="Activity heatmap" disabled={disabled}>
      <Text>
        <p>
          Guests see a square for every day on the overview, its colour stronger the more you
          played, and can read how often you played on each day. They also read when your longest
          streak was.
        </p>
        <p>Without it, they see neither, only how many days your streaks are.</p>
      </Text>
      <Example>
        <Heatmap
          days={DAYS}
          today={TODAY}
          current={{ days: 5, first: "2025-12-24", last: TODAY }}
        />
      </Example>
    </HelpButton>
  );
}

export function ShowMoreHelp({ disabled }: { disabled: boolean }) {
  return (
    <HelpButton about="Show more (top 25)" disabled={disabled}>
      <Text>
        <p>
          The overview shows the first 5 artists and albums and the first 10 tracks. With this on,
          guests get the button &quot;Show more&quot; on each list, which opens its top 25.
        </p>
        <p>
          Without it, there is no button, and Cassetta&apos;s API gives guests at most 10 entries
          per list too.
        </p>
        <p>In Rewind, it raises the cover wall to 18 covers instead of 9.</p>
      </Text>
    </HelpButton>
  );
}

export function CalendarHelp({ disabled }: { disabled: boolean }) {
  return (
    <HelpButton about="Overview: calendar periods" disabled={disabled}>
      <Text>
        <p>
          A calendar period is a fixed one: the year 2025, March 2025, a week from Monday to Sunday
          or a single day. The periods of the overview move with today instead, such as the last 30
          days.
        </p>
        <p>
          Guests see no difference on the pages. This decides what Cassetta&apos;s API answers when
          someone who isn&apos;t signed in asks it for the statistics of such a period, however far
          back.
        </p>
        <p>
          If nobody needs that, you can turn all of them off. What guests may open in Rewind has its
          own settings, below.
        </p>
      </Text>
    </HelpButton>
  );
}
