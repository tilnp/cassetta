import { useState, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveGuestAccess } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { TIMEFRAME_KINDS, type TimeframeKind } from "../../timeframes";

const DAILY = "Reveals daily listening habits.";

// The kinds in the owner's order (PR #11 review): calendar periods from coarse to fine, then the rolling ones, then
// a custom range; the fine ones say what they reveal. Saved in the API's order (TIMEFRAME_KINDS).
const CHOICES: readonly (readonly [TimeframeKind, string, string?])[] = [
  ["all-time", "All time"],
  ["year", "Any year"],
  ["month", "Any month"],
  ["week", "Any week", DAILY],
  ["day", "Any day", DAILY],
  ["last-7-days", "Last 7 days", DAILY],
  ["last-30-days", "Last 30 days"],
  ["last-365-days", "Last 365 days"],
  ["custom", "Custom range", "A guest's range covers whole calendar months."],
];

const DEFAULT_KINDS: readonly TimeframeKind[] = ["month", "year", "all-time"];

// GuestAccessCard: what guests may see (ADR-0014 amendment 2026-12-13), saved together, in two groups (owner,
// 2026-12-13): the periods, shared by the overview and Rewind, and the revealing details, each its own toggle (the
// heatmap; Rewind's in M10). The admin always sees everything. The server enforces it; this only chooses.
export function GuestAccessCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [chosen, setChosen] = useState<Set<TimeframeKind>>(
    () => new Set(settings?.guestAccess.timeframes ?? DEFAULT_KINDS),
  );
  const [heatmap, setHeatmap] = useState(settings?.guestAccess.heatmap ?? false);
  const showMore = settings?.guestAccess.showMore ?? false;
  const save = useSaveGuestAccess();
  const admin = useIsAdmin();

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    setChanged(false);
    save.mutate({
      timeframes: TIMEFRAME_KINDS.map(([k]) => k).filter((k) => chosen.has(k)),
      heatmap,
      showMore,
    });
  }

  // "Saved" describes the choices only until one changes, during the save or after it; Save stays disabled while a
  // save is on its way, which keeps its outcome.
  const [changed, setChanged] = useState(false);
  function clearSaved() {
    setChanged(true);
  }

  function toggle(kind: TimeframeKind, on: boolean) {
    clearSaved();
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
      <form onSubmit={submit} className="flex flex-col gap-4">
        <p className="text-muted text-sm">
          What visitors who aren't signed in may see. You always see everything.
        </p>
        <fieldset className="flex flex-col gap-1" aria-describedby="guest-periods-hint">
          <legend className="text-sm font-medium">Periods</legend>
          <p id="guest-periods-hint" className="text-muted mb-2 text-[13px]">
            Shared by the overview and Rewind.
          </p>
          {CHOICES.map(([kind, label, hint]) => (
            <CheckboxField
              key={kind}
              label={label}
              hint={hint}
              checked={chosen.has(kind)}
              disabled={!settings}
              onChange={(e) => {
                toggle(kind, e.target.checked);
              }}
            />
          ))}
          <p className="text-warning min-h-5 text-sm">
            {chosen.size === 0 && "Guests see no statistics."}
          </p>
        </fieldset>
        <fieldset className="flex flex-col gap-1" aria-describedby="guest-details-hint">
          <legend className="text-sm font-medium">Revealing details</legend>
          <p id="guest-details-hint" className="text-muted mb-2 text-[13px]">
            Each is off until you turn it on.
          </p>
          <CheckboxField
            label="Activity heatmap"
            hint="Shows plays per day, so it reveals daily listening habits."
            checked={heatmap}
            disabled={!settings}
            onChange={(e) => {
              clearSaved();
              setHeatmap(e.target.checked);
            }}
          />
        </fieldset>
        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" disabled={!settings || save.isPending}>
            Save guest access
          </Button>
          <span className="text-sm" aria-live="polite">
            {save.isSuccess && !changed && <span role="status">Guest access saved.</span>}
          </span>
        </div>
        {save.isError && <FormMessage>{genericFailure(save.error, admin)}</FormMessage>}
      </form>
    </Card>
  );
}
