import type { Schemas } from "../../../api/client";
import type { Cards } from "../Collage";
import { Breakdown } from "./Breakdown";
import { CoverWall } from "./CoverWall";
import { Clock, Weekdays } from "./Habits";
import { MainCard } from "./MainCard";
import { albumsOf, artistsOf, TopCard, tracksOf } from "./TopCard";

// cardsOf are the cards of an answer (GET /api/rewind/{period}): one the server left out, for want of data or because it isn't
// for this viewer, isn't there (ADR-0033, ADR-0034).
export function cardsOf(rewind: Schemas["Rewind"]): Cards {
  const { main, topArtists, coverWall, topTracks, topReleases, breakdown, clock, weekdays } =
    rewind;
  return {
    main: () => <MainCard main={main} />,
    ...(topArtists && { topArtists: (room) => <TopCard {...artistsOf(topArtists)} room={room} /> }),
    ...(coverWall && { coverWall: (room) => <CoverWall releases={coverWall} room={room} /> }),
    ...(topReleases && {
      topReleases: (room) => <TopCard {...albumsOf(topReleases)} room={room} />,
    }),
    ...(topTracks && { topTracks: (room) => <TopCard {...tracksOf(topTracks)} room={room} /> }),
    ...(breakdown && { breakdown: () => <Breakdown breakdown={breakdown} /> }),
    ...(clock && { clock: () => <Clock clock={clock} /> }),
    ...(weekdays && { weekdays: () => <Weekdays weekdays={weekdays} /> }),
  };
}
