import type { Schemas } from "../../../api/client";
import { LEAD_SHADE, plays } from "../../home/TopList";
import { RewindCard, type Room } from "../Collage";
import { dateText, percent } from "../dates";
import { Art, Line, Lines } from "./parts";

interface Entry {
  id: number;
  rank: number;
  name: string;
  sub?: string;
  plays: number;
  cover: Schemas["Cover"] | null;
}

interface Top {
  title: string;
  entries: Entry[];
  // Of the first entry: an artist's part of all plays, and since when it is known.
  share?: string | undefined;
  since?: string | undefined;
}

export function artistsOf({ artists, share, since }: Schemas["RewindTopArtists"]): Top {
  const from = dateText(since);
  return {
    title: "Top artists",
    entries: artists,
    share: `${percent(share)} of all plays`,
    since: from ? `With you since ${from}` : undefined,
  };
}

export function albumsOf(releases: Schemas["ReleaseEntry"][]): Top {
  return { title: "Top albums", entries: releases.map((r) => ({ ...r, sub: r.artist.name })) };
}

// creditOf is a track's credit as the charts write it: the artists it was played under, else its artist.
export function creditOf(track: Pick<Schemas["TrackEntry"], "credit" | "artist">): string {
  return track.credit.length > 0 ? track.credit.map((c) => c.name).join(", ") : track.artist.name;
}

export function tracksOf(tracks: Schemas["TrackEntry"][]): Top {
  return { title: "Top tracks", entries: tracks.map((t) => ({ ...t, sub: creditOf(t) })) };
}

// Hero is the first entry over its cover, which fills the box.
function Hero({
  entry,
  share,
  since,
  className,
}: Pick<Top, "share" | "since"> & { entry: Entry; className: string }) {
  const figures = [plays(entry.plays), share].filter(Boolean).join(" · ");
  return (
    <div data-hero className={`relative min-h-0 ${className}`}>
      <Art of={entry} className="absolute! inset-0" />
      <div
        className={`text-on-art absolute inset-x-0 bottom-0 flex flex-col rounded-b-md px-3 pb-2.5 ${LEAD_SHADE}`}
      >
        <span className="truncate text-xl leading-7 font-semibold" title={entry.name}>
          <span className="sr-only">{entry.rank} </span>
          {entry.name}
        </span>
        {entry.sub && (
          <span className="text-on-art/85 truncate text-[0.8125rem]" title={entry.sub}>
            {entry.sub}
          </span>
        )}
        <span className="text-on-art/85 truncate text-[0.8125rem] font-medium" title={figures}>
          {figures}
        </span>
        {since && (
          <span className="text-on-art/85 truncate text-[0.8125rem]" title={since}>
            {since}
          </span>
        )}
      </div>
    </div>
  );
}

// TopCard is a top five (ADR-0033): the first entry over its cover with the other four beside it, or below it where there is no
// room; in a card one row tall the first three; in the smallest the first alone.
export function TopCard({ title, entries, share, since, room }: Top & { room: Room }) {
  const [first, ...rest] = entries;
  if (!first) return null;
  const lines = (some: Entry[]) =>
    some.map((e) => <Line key={e.id} of={e} rank={e.rank} sub={e.sub} value={plays(e.plays)} />);
  if (room.height > 1) {
    return (
      <RewindCard title={title}>
        <div
          className={`flex min-h-0 flex-1 ${room.wide ? "gap-4 [--line:3.5rem] [--row-art:3.25rem]" : "flex-col gap-2 [--row-art:2.25rem]"}`}
        >
          {/* Beside the list a square, but never so wide that the names have no room. */}
          <Hero
            entry={first}
            {...{ share, since }}
            className={
              room.wide && rest.length > 0
                ? "aspect-square h-full max-w-[40%] shrink-0"
                : "w-full flex-1"
            }
          />
          {rest.length > 0 && (
            <ol
              start={2}
              className={`flex min-w-0 flex-col justify-evenly gap-1 ${room.wide ? "flex-1" : ""}`}
            >
              {lines(rest)}
            </ol>
          )}
        </div>
      </RewindCard>
    );
  }
  if (room.width > 1) {
    return (
      <RewindCard title={title}>
        <Lines>{lines(entries.slice(0, 3))}</Lines>
      </RewindCard>
    );
  }
  return (
    <RewindCard title={title}>
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <Art of={first} className="size-20" />
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-semibold" title={first.name}>
            {first.name}
          </span>
          {first.sub && (
            <span className="text-muted truncate text-[0.8125rem]" title={first.sub}>
              {first.sub}
            </span>
          )}
          <span className="text-[0.8125rem]">{plays(first.plays)}</span>
        </span>
      </div>
    </RewindCard>
  );
}
