import type { Schemas } from "../api/client";

type Card = Schemas["RewindCard"];
type Kind = Schemas["RewindKind"];
type Guests = Schemas["RewindCardPeriod"]["guests"];

const all: Kind[] = ["week", "month", "year", "all-time"];
const notWeek = all.slice(1);
const longest = all.slice(2);
const calendar = all.slice(0, 3);

// Each card with its periods and what guests get of it on one that is open to them: the default guest access.
const cards: [Card, Kind[], Guests][] = [
  ["coverWall", all, "half-the-covers"],
  ["topArtists", all, "exact-dates"],
  ["topTracks", all, "shown"],
  ["topReleases", all, "shown"],
  ["onRepeat", notWeek, "exact-dates"],
  ["loyal", longest, "shown"],
  ["duo", all, "shown"],
  ["deepDives", notWeek, "shown"],
  ["breakdown", all, "single-days-off"],
  ["clock", all, "listening-habits-off"],
  ["weekdays", notWeek, "listening-habits-off"],
  ["topDays", notWeek, "single-days-off"],
  ["discoveries", calendar, "shown"],
  ["climbers", calendar, "shown"],
  ["comebacks", notWeek, "exact-dates"],
  ["diversity", all, "shown"],
  ["milestones", all, "exact-dates"],
  ["artistMilestones", all, "exact-dates"],
  ["releaseMilestones", all, "exact-dates"],
  ["trackMilestones", all, "exact-dates"],
  ["session", all, "exact-dates"],
  ["binge", all, "exact-dates"],
  ["bookends", longest, "never"],
];

const by = { week: "day", month: "day", year: "month", "all-time": "year" } as const;

// rewindCards are the cards as the server answers them on a new installation, those in off switched off. guests are what guests
// get instead: of a card in every period, or of one in one period.
export function rewindCards(
  off: Card[] = [],
  guests: Partial<Record<Card, Guests | Partial<Record<Kind, Guests>>>> = {},
): Schemas["RewindCards"] {
  return cards.map(([card, kinds, open]) => ({
    card,
    on: !off.includes(card),
    periods: kinds.map((kind) => {
      const other = guests[card];
      const closed = open !== "never" && (kind === "week" || kind === "all-time");
      const usual = closed
        ? "period-closed"
        : card === "breakdown" && kind === "year"
          ? "shown"
          : open;
      return {
        kind,
        ...(card === "breakdown" ? { by: by[kind] } : {}),
        guests: (typeof other === "string" ? other : other?.[kind]) ?? usual,
      };
    }),
  }));
}
