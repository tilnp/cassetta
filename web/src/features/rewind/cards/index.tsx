import type { ReactNode } from "react";

import type { Schemas } from "../../../api/client";
import type { Cards, Room } from "../Collage";
import { Breakdown } from "./Breakdown";
import { Climbers } from "./Climbers";
import { Comebacks } from "./Comebacks";
import { CoverWall } from "./CoverWall";
import { Discoveries } from "./Discoveries";
import { DeepDives, Loyal } from "./Favourites";
import { Binge, Diversity, Duo, OnRepeat, Session } from "./Facts";
import { Clock, Weekdays } from "./Habits";
import { MainCard } from "./MainCard";
import {
  AlbumMilestones,
  ArtistMilestones,
  Bookends,
  Milestones,
  TrackMilestones,
} from "./Milestones";
import { TopDays } from "./TopDays";
import { albumsOf, artistsOf, TopCard, tracksOf } from "./TopCard";

// given is a card for its data, none without.
function given<T>(data: T | undefined, card: (data: T, room: Room) => ReactNode) {
  return data === undefined ? undefined : (room: Room) => card(data, room);
}

// cardsOf are the cards of an answer (GET /api/rewind/{period}): one the server left out, for want of data or because it isn't
// for this viewer, isn't there (ADR-0033, ADR-0034). today is the viewer's, null while unknown.
export function cardsOf(r: Schemas["Rewind"], today: string | null): Cards {
  return {
    main: () => <MainCard main={r.main} />,
    topArtists: given(r.topArtists, (d, room) => <TopCard {...artistsOf(d)} room={room} />),
    topReleases: given(r.topReleases, (d, room) => <TopCard {...albumsOf(d)} room={room} />),
    topTracks: given(r.topTracks, (d, room) => <TopCard {...tracksOf(d)} room={room} />),
    coverWall: given(r.coverWall, (d, room) => <CoverWall releases={d} room={room} />),
    breakdown: given(r.breakdown, (d) => <Breakdown breakdown={d} today={today} />),
    clock: given(r.clock, (d) => <Clock clock={d} />),
    weekdays: given(r.weekdays, (d) => <Weekdays weekdays={d} />),
    discoveries: given(r.discoveries, (d, room) => <Discoveries discoveries={d} room={room} />),
    comebacks: given(r.comebacks, (d, room) => <Comebacks comebacks={d} room={room} />),
    climbers: given(r.climbers, (d, room) => <Climbers climbers={d} room={room} />),
    topDays: given(r.topDays, (d, room) => <TopDays topDays={d} room={room} />),
    onRepeat: given(r.onRepeat, (d) => <OnRepeat onRepeat={d} />),
    session: given(r.session, (d) => <Session session={d} />),
    binge: given(r.binge, (d) => <Binge binge={d} />),
    duo: given(r.duo, (d) => <Duo duo={d} />),
    diversity: given(r.diversity, (d) => <Diversity diversity={d} />),
    deepDives: given(r.deepDives, (d) => <DeepDives deepDives={d} />),
    loyal: given(r.loyal, (d, room) => (
      <Loyal loyal={d} per={r.period.kind === "year" ? "month" : "year"} room={room} />
    )),
    milestones: given(r.milestones, (d, room) => <Milestones milestones={d} room={room} />),
    artistMilestones: given(r.artistMilestones, (d) => <ArtistMilestones reached={d} />),
    releaseMilestones: given(r.releaseMilestones, (d) => <AlbumMilestones reached={d} />),
    trackMilestones: given(r.trackMilestones, (d) => <TrackMilestones reached={d} />),
    bookends: given(r.bookends, (d) => <Bookends bookends={d} />),
  };
}
