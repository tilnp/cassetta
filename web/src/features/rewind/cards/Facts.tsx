import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { plays, playsParts } from "../../home/TopList";
import { dateText, lengthParts, percentParts } from "../dates";
import { Fact } from "./parts";
import { creditOf } from "./TopCard";

// OnRepeat is the track with the most plays within one week.
export function OnRepeat({ onRepeat }: { onRepeat: Schemas["RewindOnRepeat"] }) {
  const { track, week } = onRepeat;
  const when = dateText(week);
  return (
    <Fact
      title="On repeat"
      figure={playsParts(onRepeat.plays)}
      lines={[track.name, creditOf(track), when ? `In one week: ${when}` : "In one week"]}
      of={[track]}
    />
  );
}

// Session is the longest run of listens without half an hour's pause.
export function Session({ session }: { session: Schemas["RewindSession"] }) {
  return (
    <Fact
      title="Longest session"
      figure={lengthParts(session.seconds)}
      lines={[`${plays(session.plays)} without a break`, dateText(session.date)]}
    />
  );
}

// Binge is the artist heard most times in a row.
export function Binge({ binge }: { binge: Schemas["RewindBinge"] }) {
  const when = dateText(binge.date);
  return (
    <Fact
      title="Biggest binge"
      figure={playsParts(binge.plays)}
      lines={[binge.artist.name, when ? `In a row: ${when}` : "In a row"]}
      of={[binge.artist]}
    />
  );
}

// Duo is the two artists credited together most.
export function Duo({ duo }: { duo: Schemas["RewindDuo"] }) {
  return (
    <Fact
      title="Best duo"
      figure={playsParts(duo.plays)}
      lines={[duo.artists.map((a) => a.name).join(" & "), "Played together"]}
      of={duo.artists}
    />
  );
}

// Diversity is how much of the period its top artists were, and how many artists were heard only once.
export function Diversity({ diversity }: { diversity: Schemas["RewindDiversity"] }) {
  const { share, top, playedOnce } = diversity;
  return (
    <Fact
      title="Diversity"
      figure={percentParts(share)}
      lines={[
        top === 1 ? "of plays by one artist" : `of plays by the top ${String(top)} artists`,
        `${formatCount(playedOnce)} ${playedOnce === 1 ? "artist" : "artists"} played only once`,
      ]}
    />
  );
}
