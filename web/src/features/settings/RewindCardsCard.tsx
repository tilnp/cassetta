import { useId, useState, type SubmitEvent } from "react";
import { Link } from "react-router";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveRewindCards } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card, Skeleton } from "../../components/ui";
import { CardHelp } from "./cardExamples";
import { guestStatus } from "./guestStatus";
import { CARD_GROUPS, CARD_NAMES, KIND_NAMES, type RewindCardId } from "./rewindCards";

type Period = Schemas["RewindCardPeriod"];

// RewindCardsCard is Settings › Rewind (docs/design.md, Settings): which cards Rewind has, for everyone (ADR-0033). The server leaves the
// others out; this only chooses.
export function RewindCardsCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  // choices are the cards switched since the last save; the others are as stored, also when another tab or device changes them meanwhile.
  const [choices, setChoices] = useState<ReadonlyMap<RewindCardId, boolean>>(new Map());
  // "Saved" describes the choices only until one changes, during the save or after it (as in ScheduleForm).
  const [changed, setChanged] = useState(false);
  const save = useSaveRewindCards();
  const admin = useIsAdmin();
  const known = new Map(settings?.rewindCards.map((c) => [c.card, c]));
  const isOn = (card: RewindCardId) => choices.get(card) ?? known.get(card)?.on ?? true;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!settings) return; // the button waits for them
    setChanged(false);
    const off = settings.rewindCards.map((c) => c.card).filter((c) => !isOn(c));
    save.mutate(
      { off },
      {
        onSuccess: () => {
          // What was sent is stored now; a card switched away from it during the save stays a choice.
          setChoices((now) => new Map([...now].filter(([c, on]) => on === off.includes(c))));
        },
      },
    );
  }

  function toggle(card: RewindCardId, on: boolean) {
    setChanged(true);
    setChoices((old) => {
      const next = new Map(old).set(card, on);
      // Back at what is stored, it is no choice; during a save, what will be stored is known only at its end.
      if (!save.isPending && known.get(card)?.on === on) next.delete(card);
      return next;
    });
  }

  return (
    <Card title="Cards on Rewind" headingId="settings-rewind" geometry="settings-rewind">
      <form onSubmit={submit} className="flex flex-col gap-5">
        <div className="text-muted flex max-w-prose flex-col gap-2 text-sm">
          <p>
            Switching a card off removes it for you and for guests. It removes the card, not the
            information: other cards and pages may still show it.
          </p>
          <p>
            <GuestAccessLink /> decides what guests may see. &quot;In numbers&quot; is always shown.
          </p>
        </div>
        {CARD_GROUPS.map(({ name, cards }) => (
          <fieldset key={name} className="flex flex-col gap-1">
            <legend className="mb-1 text-sm font-medium">{name}</legend>
            {cards.map((card) => (
              <Row
                key={card}
                card={card}
                on={isOn(card)}
                coverArt={settings?.coverArt.enabled ?? true}
                periods={known.get(card)?.periods}
                onToggle={toggle}
              />
            ))}
          </fieldset>
        ))}
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" disabled={!settings || save.isPending}>
            Save cards
          </Button>
          <span className="text-sm" aria-live="polite">
            {save.isSuccess && !changed && <span role="status">Cards saved.</span>}
          </span>
        </div>
        {save.isError && <FormMessage>{genericFailure(save.error, admin)}</FormMessage>}
      </form>
    </Card>
  );
}

// Row is one card: its checkbox, and beside it, or under it on a phone, the periods it is on, then what guests get of it by the stored guest
// access; without either while the settings load.
function Row({
  card,
  on,
  coverArt,
  periods,
  onToggle,
}: {
  card: RewindCardId;
  on: boolean;
  coverArt: boolean;
  periods: readonly Period[] | undefined;
  onToggle: (card: RewindCardId, on: boolean) => void;
}) {
  const id = useId();
  const { text, switched } = !on
    ? { text: "Off for you and guests", switched: false }
    : card === "coverWall" && !coverArt
      ? { text: "Not shown, Cover art is off", switched: false }
      : guestStatus(periods ?? []);
  return (
    <div
      data-row={card}
      className="flex flex-col gap-y-1 pb-2 md:grid md:grid-cols-[minmax(0,1fr)_auto] md:items-center md:gap-x-4 md:gap-y-0"
    >
      <CheckboxField
        label={CARD_NAMES[card]}
        help={<CardHelp card={card} disabled={!periods} />}
        checked={on}
        disabled={!periods}
        aria-describedby={periods && id}
        onChange={(e) => {
          onToggle(card, e.target.checked);
        }}
      />
      {periods ? (
        <Periods card={card} periods={periods} />
      ) : (
        <Skeleton className="ml-6 h-5 w-48 md:ml-0" />
      )}
      {periods ? (
        <p id={id} className="text-muted pl-6 text-[0.8125rem] leading-5 md:col-span-2">
          {text}
          {switched && (
            <>
              {" · "}
              <GuestAccessLink />
            </>
          )}
        </p>
      ) : (
        <Skeleton className="ml-6 h-5 w-56 md:col-span-2" />
      )}
    </div>
  );
}

// Periods are the kinds of period a card is on, as quiet tags: they say something, there is nothing to choose.
function Periods({ card, periods }: { card: RewindCardId; periods: readonly Period[] }) {
  return (
    <ul
      aria-label={`Periods with ${CARD_NAMES[card]}`}
      className="flex flex-wrap gap-1 pl-6 md:justify-end md:pl-0"
    >
      {periods.map((p) => (
        <li key={p.kind} className="bg-surface-2 text-muted rounded-sm px-1.5 text-xs leading-5">
          {p.by ? `${KIND_NAMES[p.kind]}: by ${p.by}` : KIND_NAMES[p.kind]}
        </li>
      ))}
    </ul>
  );
}

function GuestAccessLink() {
  return (
    <Link
      to="/settings/guest-access"
      className="text-accent whitespace-nowrap underline underline-offset-2"
    >
      Guest access
    </Link>
  );
}
