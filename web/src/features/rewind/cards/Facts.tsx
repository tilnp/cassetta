import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { plays } from "../../home/TopList";
import { dateText, lengthOf } from "../dates";
import { Fact } from "./parts";
import { creditOf } from "./TopCard";

// OnRepeat is the track with the most plays within one week.
export function OnRepeat({ onRepeat }: { onRepeat: Schemas["RewindOnRepeat"] }) {
  const { track, week } = onRepeat;
  const when = dateText(week);
  return (
    <Fact
      title="On repeat"
      figure={plays(onRepeat.plays)}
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
      figure={lengthOf(session.seconds)}
      lines={[`${plays(session.plays)} without a break`, dateText(session.date)]}
    />
  );
}

// Binge is the artist heard most times in a row.
export function Binge({ binge }: { binge: Schemas["RewindBinge"] }) {
  return (
    <Fact
      title="Biggest binge"
      figure={`${formatCount(binge.plays)} in a row`}
      lines={[binge.artist.name, dateText(binge.date)]}
      of={[binge.artist]}
    />
  );
}
