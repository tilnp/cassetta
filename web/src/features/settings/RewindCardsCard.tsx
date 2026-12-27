import { useState, type SubmitEvent } from "react";
import { Link } from "react-router";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveRewindCards } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { CARD_GROUPS, CARD_NAMES, type RewindCardId } from "./rewindCards";

// RewindCardsCard is Settings › Rewind (docs/design.md, Settings): which cards Rewind has, for everyone (ADR-0033). The server leaves the
// others out; this only chooses.
export function RewindCardsCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [off, setOff] = useState<ReadonlySet<RewindCardId>>(
    () => new Set(settings?.rewindCards.filter((c) => !c.on).map((c) => c.card)),
  );
  // "Saved" describes the choices only until one changes, during the save or after it (as in ScheduleForm).
  const [changed, setChanged] = useState(false);
  const save = useSaveRewindCards();
  const admin = useIsAdmin();

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!settings) return; // the button waits for them
    setChanged(false);
    save.mutate({ off: settings.rewindCards.map((c) => c.card).filter((c) => off.has(c)) });
  }

  function toggle(card: RewindCardId, on: boolean) {
    setChanged(true);
    setOff((old) => {
      const next = new Set(old);
      if (on) next.delete(card);
      else next.add(card);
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
              <CheckboxField
                key={card}
                label={CARD_NAMES[card]}
                checked={!off.has(card)}
                disabled={!settings}
                onChange={(e) => {
                  toggle(card, e.target.checked);
                }}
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

function GuestAccessLink() {
  return (
    <Link to="/settings/guest-access" className="text-accent underline underline-offset-2">
      Guest access
    </Link>
  );
}
