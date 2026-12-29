import { useState, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveGuestAccess } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { HeatmapHelp, ShowMoreHelp } from "./guestHelp";
import { draftOf, rewindOf } from "./guestRewind";
import { GuestRewindFields } from "./GuestRewindFields";

const DAILY = "Reveals daily listening habits.";

type GuestKind = Schemas["GuestTimeframeKind"];

// The overview's periods (docs/design.md, Guest access; owner, review of PR #12): the rolling windows, labelled
// like the picker's segments, then all time and a custom range.
const OVERVIEW: readonly (readonly [GuestKind, string, string?])[] = [
  ["last-24-hours", "Day", DAILY],
  ["last-7-days", "Week", DAILY],
  ["last-30-days", "Month"],
  ["last-365-days", "Year"],
  ["all-time", "All time"],
  [
    "custom",
    "Custom range",
    "A guest's range covers whole calendar months, however far back: Rewind's limits don't apply to it.",
  ],
];

// The defaults (ADR-0014 amendment 2026-12-29), shown until the settings load.
const DEFAULT_KINDS: readonly GuestKind[] = ["last-30-days", "last-365-days", "all-time"];

// GuestAccessCard: what guests may see (ADR-0014, ADR-0015), saved together in one request, in three groups (owner,
// review of PR #12; ADR-0034): the overview's periods, what guests may open in Rewind, and the revealing details, each its own toggle (the heatmap, the top 25). The admin always sees everything. The server enforces it; this only chooses.
export function GuestAccessCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [chosen, setChosen] = useState<Set<GuestKind>>(
    () => new Set(settings?.guestAccess.timeframes ?? DEFAULT_KINDS),
  );
  const [heatmap, setHeatmap] = useState(settings?.guestAccess.heatmap ?? true);
  const [showMore, setShowMore] = useState(settings?.guestAccess.showMore ?? false);
  const [rewind, setRewind] = useState(() => draftOf(settings?.guestAccess.rewind));
  const save = useSaveGuestAccess();
  const admin = useIsAdmin();

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!settings) return; // the button waits for them
    setChanged(false);
    save.mutate({
      timeframes: OVERVIEW.map(([k]) => k).filter((k) => chosen.has(k)),
      heatmap,
      showMore,
      rewind: rewindOf(rewind, settings.guestAccess.rewind),
    });
  }

  // "Saved" describes the choices only until one changes, during the save or after it; Save stays disabled while a
  // save is on its way, which keeps its outcome.
  const [changed, setChanged] = useState(false);
  function clearSaved() {
    setChanged(true);
  }

  function toggle(kind: GuestKind, on: boolean) {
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
        <fieldset className="flex flex-col gap-1" aria-describedby="guest-overview-hint">
          <legend className="text-sm font-medium">Overview periods</legend>
          <p id="guest-overview-hint" className="text-muted mb-2 text-[0.8125rem]">
            Day, Week, Month and Year are the last 24 hours, 7, 30 and 365 days.
          </p>
          {OVERVIEW.map(([kind, label, hint]) => (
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
            {!OVERVIEW.some(([k]) => chosen.has(k)) && "Guests see no statistics on the overview."}
          </p>
          <p className="text-muted text-[0.8125rem]">
            Turning off Day removes that period for guests, but a single day&apos;s activity can
            still be worked out by comparing other periods.
          </p>
        </fieldset>
        <GuestRewindFields
          value={rewind}
          habitsOff={
            settings?.rewindCards.some(
              (c) => c.on && (c.card === "clock" || c.card === "weekdays"),
            ) === false
          }
          disabled={!settings}
          onChange={(next) => {
            clearSaved();
            setRewind(next);
          }}
        />
        <fieldset className="flex flex-col gap-1">
          <legend className="mb-2 text-sm font-medium">Revealing details</legend>
          <CheckboxField
            label="Activity heatmap"
            help={<HeatmapHelp disabled={!settings} />}
            hint="Shows plays per day, so it reveals daily listening habits."
            checked={heatmap}
            disabled={!settings}
            onChange={(e) => {
              clearSaved();
              setHeatmap(e.target.checked);
            }}
          />
          <CheckboxField
            label="Show more (top 25)"
            help={<ShowMoreHelp disabled={!settings} />}
            hint="Without it a guest sees at most 10 entries per top list."
            checked={showMore}
            disabled={!settings}
            onChange={(e) => {
              clearSaved();
              setShowMore(e.target.checked);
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
