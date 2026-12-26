import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { RewindCard, type Room } from "../Collage";
import { Art, Line, Lines } from "./parts";

// DeepDives are the albums with the most different tracks played: never "completed", as an album's length isn't known.
export function DeepDives({ deepDives }: { deepDives: Schemas["RewindDeepDive"][] }) {
  return (
    <RewindCard title="Deep dives">
      <Lines>
        {deepDives.slice(0, 3).map(({ release, tracks }) => (
          <Line
            key={release.id}
            of={release}
            sub={`${formatCount(tracks)} tracks played · ${release.artist.name}`}
          />
        ))}
      </Lines>
    </RewindCard>
  );
}

// Loyal are the artists in the top ten of every full month of a year, or of every year: as many covers as fit, and how many there
// are.
export function Loyal({
  loyal,
  per,
  room,
}: {
  loyal: Schemas["RewindLoyal"];
  per: "month" | "year";
  room: Room;
}) {
  const { artists } = loyal;
  const n = Math.max(1, Math.floor((room.inner + 0.75) / 4.75)); // covers of 4 rem, 0.75 apart
  const parts = `${artists.length === 1 ? "1 artist" : `${String(artists.length)} artists`} in the top 10 of all ${String(loyal.parts)} ${per}s`;
  return (
    <RewindCard title="Loyal favourites">
      <p className="text-muted truncate text-[0.8125rem] leading-4" title={parts}>
        {parts}
      </p>
      <ul className="flex min-h-0 flex-1 items-center gap-3">
        {artists.slice(0, n).map((a) => (
          <li key={a.id} title={a.name} className="flex w-16 min-w-0 flex-col gap-1">
            <Art of={a} className="size-16" />
            <span className="truncate text-xs">{a.name}</span>
          </li>
        ))}
      </ul>
    </RewindCard>
  );
}
