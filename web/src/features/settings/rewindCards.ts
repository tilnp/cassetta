import type { Schemas } from "../../api/client";

export type RewindCardId = Schemas["RewindCard"];

// CARD_NAMES are the cards' titles on Rewind; the breakdown's says all of its versions.
export const CARD_NAMES: Record<RewindCardId, string> = {
  coverWall: "Cover wall",
  topArtists: "Top artists",
  topTracks: "Top tracks",
  topReleases: "Top albums",
  onRepeat: "On repeat",
  loyal: "Loyal favourites",
  duo: "Best duo",
  deepDives: "Deep dives",
  breakdown: "Plays by day, month or year",
  clock: "Listening clock",
  weekdays: "Weekdays",
  topDays: "Top days",
  discoveries: "New discoveries",
  climbers: "Climbers and fallers",
  comebacks: "Comebacks",
  diversity: "Diversity",
  milestones: "Your milestones",
  artistMilestones: "Artist milestones",
  releaseMilestones: "Album milestones",
  trackMilestones: "Track milestones",
  session: "Longest session",
  binge: "Biggest binge",
  bookends: "Bookends",
};

// KIND_NAMES are the kinds of period, as Rewind's own segments and the guest access name them.
export const KIND_NAMES: Record<Schemas["RewindKind"], string> = {
  week: "Week",
  month: "Month",
  year: "Year",
  "all-time": "All time",
};

// CARD_GROUPS are the cards as Settings › Rewind shows them (docs/design.md, Settings).
export const CARD_GROUPS: readonly { name: string; cards: readonly RewindCardId[] }[] = [
  {
    name: "Most played",
    cards: [
      "coverWall",
      "topArtists",
      "topTracks",
      "topReleases",
      "onRepeat",
      "loyal",
      "duo",
      "deepDives",
    ],
  },
  { name: "Over time", cards: ["breakdown", "clock", "weekdays", "topDays"] },
  { name: "What changed", cards: ["discoveries", "climbers", "comebacks", "diversity"] },
  {
    name: "Milestones",
    cards: ["milestones", "artistMilestones", "releaseMilestones", "trackMilestones"],
  },
  { name: "Records", cards: ["session", "binge", "bookends"] },
];
