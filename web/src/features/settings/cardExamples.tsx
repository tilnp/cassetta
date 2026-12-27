import { useId, type ReactNode } from "react";

import { HelpButton } from "../../components/HelpButton";
import { cardsOf } from "../rewind/cards";
import { Collage } from "../rewind/Collage";
import { EXAMPLE } from "./exampleRewind";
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
const ABOUT: Partial<Record<RewindCardId, string>> = {
  breakdown:
    "How your plays spread over the period: by day in a week or a month, by month in a year, by year in all time.",
  clock: "At which hours of the day you listen, added up over the period.",
  weekdays: "On which days of the week you listen, added up over the period.",
  topDays: "The three days with the most plays, and the longest run of days with a listen.",
};

// CardHelp explains a card beside its name in Settings › Rewind.
export function CardHelp({ card, disabled }: { card: RewindCardId; disabled: boolean }) {
  return (
    <HelpButton about={CARD_NAMES[card]} disabled={disabled}>
      <Text>
        <p>{ABOUT[card]}</p>
      </Text>
      <CardsExample cards={[card]} />
    </HelpButton>
  );
}
