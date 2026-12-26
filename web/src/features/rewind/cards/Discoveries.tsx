import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { plays } from "../../home/TopList";
import { RewindCard, type Room } from "../Collage";
import { Line, Lines } from "./parts";

const COUNTS = [
  ["artists", "artist"],
  ["releases", "album"],
  ["tracks", "track"],
] as const;

// Discoveries is what was heard for the first time ever: how many artists, albums and tracks, and the new artists played most, the
// biggest find first (ADR-0033).
export function Discoveries({
  discoveries,
  room,
}: {
  discoveries: Schemas["RewindDiscoveries"];
  room: Room;
}) {
  const { find, top } = discoveries;
  const shown = room.height > 1 ? 5 : room.wide ? 3 : 1;
  // Below 5 plays there is no biggest find, so a card with room for one artist names none.
  const artists = shown === 1 ? (find ? [find] : []) : top.slice(0, shown);
  return (
    <RewindCard title="New discoveries">
      <div
        className={`flex min-h-0 flex-1 gap-x-6 ${room.wide && room.height === 1 ? "" : "flex-col justify-between"}`}
      >
        <dl className="flex shrink-0 items-center gap-5">
          {COUNTS.map(([key, one]) => (
            <div key={key} className="flex flex-col">
              <dt className="text-muted text-[0.8125rem] leading-4">
                <span className="sr-only">New </span>
                {discoveries[key] === 1 ? one : `${one}s`}
              </dt>
              <dd className="order-first text-2xl leading-7 font-semibold tracking-tight">
                {formatCount(discoveries[key])}
              </dd>
            </div>
          ))}
        </dl>
        {artists.length > 0 && (
          <div
            className={`flex min-h-0 min-w-0 flex-col ${shown === 1 ? "" : "flex-1"} ${room.height > 1 ? "mt-3" : ""}`}
          >
            <Lines>
              {artists.map(({ artist, plays: n }) => (
                <Line
                  key={artist.id}
                  of={artist}
                  sub={artist.id === find?.artist.id ? "Biggest find" : undefined}
                  value={plays(n)}
                />
              ))}
            </Lines>
          </div>
        )}
      </div>
    </RewindCard>
  );
}
