import { useState, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveGuestAccess } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { TIMEFRAME_KINDS, type TimeframeKind } from "../../timeframes";

// GuestTimeframesCard: the timeframe kinds guests may use; the admin may always use every kind (ADR-0014).
export function GuestTimeframesCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [chosen, setChosen] = useState<Set<TimeframeKind>>(
    () => new Set(settings?.guestAccess.timeframes ?? ["month", "year", "all-time"]),
  );
  const save = useSaveGuestAccess();
  const admin = useIsAdmin();

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    save.mutate({
      timeframes: TIMEFRAME_KINDS.map(([k]) => k).filter((k) => chosen.has(k)),
      heatmap: settings?.guestAccess.heatmap ?? false,
    });
  }

  function toggle(kind: TimeframeKind, on: boolean) {
    setChosen((old) => {
      const next = new Set(old);
      if (on) next.add(kind);
      else next.delete(kind);
      return next;
    });
  }

  return (
    <Card
      title="Guest access"
      headingId="settings-guests"
      geometry="settings-guests"
      id="guest-access"
    >
      <form onSubmit={submit} className="flex flex-col gap-3">
        <fieldset className="flex flex-col gap-2">
          <legend className="text-muted mb-2 text-sm">
            The timeframes guests may use. You can always use every one.
          </legend>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            {TIMEFRAME_KINDS.map(([kind, label]) => (
              <CheckboxField
                key={kind}
                label={label}
                checked={chosen.has(kind)}
                disabled={!settings}
                onChange={(e) => {
                  toggle(kind, e.target.checked);
                }}
              />
            ))}
          </div>
        </fieldset>
        <p className="text-warning min-h-5 text-sm">
          {chosen.size === 0 && "Guests see no statistics."}
        </p>
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" disabled={!settings || save.isPending}>
            Save guest timeframes
          </Button>
          <span className="text-sm" aria-live="polite">
            {save.isSuccess && <span role="status">Guest timeframes saved.</span>}
          </span>
        </div>
        {save.isError && <FormMessage>{genericFailure(save.error, admin)}</FormMessage>}
      </form>
    </Card>
  );
}
