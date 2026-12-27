import { useId, type ReactNode } from "react";

import { HelpButton } from "../../components/HelpButton";
import { cardsOf } from "../rewind/cards";
import { Breakdown } from "../rewind/cards/Breakdown";
import { Collage } from "../rewind/Collage";
import { BREAKDOWNS, EXAMPLE } from "./exampleRewind";
import { CARD_NAMES, type RewindCardId } from "./rewindCards";

// The examples of Rewind's cards in the helps of the settings (docs/design.md, Guest access): the cards themselves, with made-up
// numbers. A help renders its content only while it is open, so nothing of them is in the page before.

// Text is an explanation's paragraphs.
export function Text({ children }: { children: ReactNode }) {
  return <div className="flex max-w-prose flex-col gap-2 text-sm">{children}</div>;
}

// Example is the cards a setting is about; their numbers are nobody's.
export function Example({ children }: { children: ReactNode }) {
  const id = useId();
  return (
    <figure aria-labelledby={id} className="mt-5">
      <figcaption id={id} className="text-muted mb-2 text-[0.8125rem]">
        Example with made-up numbers
      </figcaption>
      {children}
    </figure>
  );
}

// CardsExample is some of Rewind's cards as the page lays them out. They ask the server for nothing: no cover, only initials.
export function CardsExample({ cards }: { cards: readonly RewindCardId[] }) {
  const all = cardsOf(EXAMPLE, null);
  return (
    <Example>
      <Collage cards={Object.fromEntries(cards.map((id) => [id, all[id]]))} />
    </Example>
  );
}

// ABOUT says what a card shows (ADR-0033 has the exact rules).
const ABOUT: Record<RewindCardId, string> = {
  topArtists:
    "The five artists you played most. The first one comes with its share of all plays and how long you have been listening to them.",
  coverWall:
    "The covers of the albums you played most, up to 18, the first ones larger. It needs at least 9 albums with a cover. The example has initials instead of covers.",
  topTracks: "The five tracks you played most.",
  topReleases: "The five albums you played most.",
  onRepeat: "The track you played most within a single week, at least 10 times.",
  loyal:
    "The artists who were in your top 10 in every month of a year, or in every year of all time.",
  duo: "The two artists you heard together on the same tracks most often, at least 10 times.",
  deepDives: "The albums of which you played the most different tracks, at least 5.",
  breakdown:
    "How your plays spread over the period: by day in a week or a month, by month in a year, by year in all time.",
  clock: "At which hours of the day you listen, added up over the period.",
  weekdays: "On which days of the week you listen, added up over the period.",
  topDays: "The three days with the most plays, and your longest run of days with a listen.",
  discoveries: "How much you heard for the first time ever, and the new artists you played most.",
  climbers: "Who moved up or down in your top 10, came into it or left it since the period before.",
  comebacks: "Artists you came back to after at least six months without them.",
  diversity:
    "How much of your listening the ten most played artists make up, and how many artists you played only once.",
  milestones:
    "The round numbers of all your plays and minutes that you reached in the period. Only you see which track it was.",
  artistMilestones: "Artists whose plays reached a round number, such as 100 or 1,000.",
  releaseMilestones: "Albums whose plays reached a round number, such as 50 or 500.",
  trackMilestones: "Tracks whose plays reached a round number, such as 25 or 100.",
  session: "The longest you listened without a break of 30 minutes.",
  binge: "The artist you played most times in a row, at least 10.",
  bookends:
    "The first and the last track of a year. All time, and a year that isn't over, have only the first.",
};

// CardHelp explains a card beside its name in Settings › Rewind; the breakdown as a month, a year and all time have it.
export function CardHelp({ card, disabled }: { card: RewindCardId; disabled: boolean }) {
  return (
    <HelpButton about={CARD_NAMES[card]} disabled={disabled}>
      <Text>
        <p>{ABOUT[card]}</p>
      </Text>
      {card === "breakdown" ? (
        <Example>
          <div className="flex flex-col gap-4">
            {BREAKDOWNS.map((b) => (
              <Collage
                key={b.by}
                cards={{ breakdown: () => <Breakdown breakdown={b} today={null} /> }}
              />
            ))}
          </div>
        </Example>
      ) : (
        <CardsExample cards={[card]} />
      )}
    </HelpButton>
  );
}
