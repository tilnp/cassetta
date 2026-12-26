import { useContext } from "react";

import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { formatDay } from "../../../timeframes";
import { Cover, plays } from "../../home/TopList";
import { RewindCard, type Room } from "../Collage";
import { dateText } from "../dates";
import { fit } from "../fit";
import { Line, Lines, UpdatedAt } from "./parts";
import { creditOf } from "./TopCard";

interface Reached {
  figure: string;
  date: string | null;
  // track is the listen's, for the admin only (ADR-0034).
  track: string | null;
}

function Timeline({ reached }: { reached: Reached[] }) {
  return (
    <ol className="flex flex-col gap-1">
      {reached.map((m) => (
        <li key={m.figure} className="flex min-h-9 flex-col justify-center">
          {/* The date goes under the figure where both have no room on one line. */}
          <span className="flex flex-wrap justify-between gap-x-3 leading-[1.125rem]">
            <span data-whole className="text-sm font-medium">
              {m.figure}
            </span>
            <span data-whole className="shrink-0 text-[0.8125rem]">
              {m.date}
            </span>
          </span>
          {m.track && (
            <span className="text-muted truncate text-xs" title={m.track}>
              {m.track}
            </span>
          )}
        </li>
      ))}
    </ol>
  );
}

// Milestones are the round numbers of all plays and of the listening time, the latest first: side by side where there is room. All of
// them are there; what doesn't fit is reached by scrolling.
export function Milestones({
  milestones,
  room,
}: {
  milestones: Schemas["RewindMilestones"];
  room: Room;
}) {
  const ofPlays = milestones.plays
    .map(({ plays: n, date, track }) => ({
      figure: plays(n),
      date: dateText(date),
      track: track && `${track.name} · ${creditOf(track)}`,
    }))
    .reverse();
  const ofMinutes = milestones.minutes
    .map(({ minutes, date }) => ({
      figure: `${formatCount(minutes)} minutes`,
      date: dateText(date),
      track: null,
    }))
    .reverse();
  const lists = [ofPlays, ofMinutes].filter((l) => l.length > 0);
  return (
    <RewindCard title="Your milestones">
      <div
        role="group"
        aria-label="Plays and listening time"
        // Scrolled with the keyboard too.
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
        tabIndex={0}
        className={`grid min-h-0 flex-1 content-start gap-x-8 gap-y-1 overflow-y-auto rounded-sm ${
          room.wide && lists.length > 1 ? "grid-cols-2" : "grid-cols-1"
        }`}
      >
        {lists.map((l) => (
          <Timeline key={l[0]?.figure} reached={l} />
        ))}
      </div>
    </RewindCard>
  );
}

export function ArtistMilestones({ reached }: { reached: Schemas["RewindArtistMilestone"][] }) {
  return (
    <RewindCard title="Artist milestones">
      <Lines>
        {reached.map((m) => (
          <Line key={m.artist.id} of={m.artist} date={dateText(m.date)} value={plays(m.plays)} />
        ))}
      </Lines>
    </RewindCard>
  );
}

export function AlbumMilestones({ reached }: { reached: Schemas["RewindReleaseMilestone"][] }) {
  return (
    <RewindCard title="Album milestones">
      <Lines>
        {reached.map((m) => (
          <Line
            key={m.release.id}
            of={m.release}
            date={dateText(m.date)}
            sub={m.release.artist.name}
            value={plays(m.plays)}
          />
        ))}
      </Lines>
    </RewindCard>
  );
}

export function TrackMilestones({ reached }: { reached: Schemas["RewindTrackMilestone"][] }) {
  return (
    <RewindCard title="Track milestones">
      <Lines>
        {reached.map((m) => (
          <Line
            key={m.track.id}
            of={m.track}
            date={dateText(m.date)}
            sub={creditOf(m.track)}
            value={plays(m.plays)}
          />
        ))}
      </Lines>
    </RewindCard>
  );
}

// Bookends are the first and the last listen of a year, or the first one alone, with their local time: for the admin only
// (ADR-0034).
export function Bookends({ bookends }: { bookends: Schemas["RewindBookends"] }) {
  const { first, last } = bookends;
  const updatedAt = useContext(UpdatedAt);
  // The time has a line of its own, a little smaller on a narrow phone, so it is whole there too, where the cover makes room for it.
  const line = (name: string, { track, at }: Schemas["RewindListen"]) => {
    const when = `${formatDay(at.slice(0, 10))}, ${at.slice(11, 16)}`;
    const whose = `${name} · ${creditOf(track)}`;
    return (
      <li className="@container flex">
        <span className="hidden self-center pr-2.5 @[12rem]:block">
          <Cover row={track} updatedAt={updatedAt} />
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-sm leading-[1.125rem] font-medium" title={track.name}>
            {track.name}
          </span>
          <span
            data-whole
            className="leading-4"
            style={fit(when, "0.75rem", { weight: "regular" })}
          >
            {when}
          </span>
          <span className="text-muted truncate text-xs" title={whose}>
            {whose}
          </span>
        </span>
      </li>
    );
  };
  return (
    <RewindCard title={last ? "Bookends" : "First listen"}>
      <Lines>
        {line("First", first)}
        {last && line("Last", last)}
      </Lines>
    </RewindCard>
  );
}
