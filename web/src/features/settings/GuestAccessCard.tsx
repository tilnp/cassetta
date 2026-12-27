import { useState, type ReactNode, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveGuestAccess } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { TIMEFRAME_KINDS, type TimeframeKind } from "../../timeframes";
import { CalendarHelp, HeatmapHelp, ShowMoreHelp } from "./guestHelp";
import { draftOf, rewindOf } from "./guestRewind";
import { GuestRewindFields } from "./GuestRewindFields";

const DAILY = "Reveals daily listening habits.";

type Choice = readonly [TimeframeKind, string, string?];

// The overview's periods (docs/design.md, Guest access; owner, review of PR #12): the rolling windows, labelled
// like the picker's segments, then all time and a custom range.
const OVERVIEW: readonly Choice[] = [
  ["last-24-hours", "Day", DAILY],
  ["last-7-days", "Week", DAILY],
  ["last-30-days", "Month"],
  ["last-365-days", "Year"],
  ["all-time", "All time"],
  ["custom", "Custom range", "A guest's range covers whole calendar months."],
];

// The calendar periods, coarse to fine: the statistics API answers them, the overview has no control for them.
const CALENDAR: readonly Choice[] = [
  ["year", "Year"],
  ["month", "Month"],
  ["week", "Week", DAILY],
  ["day", "Day", DAILY],
];

// The defaults (ADR-0014 amendment 2026-12-14), shown until the settings load: the overview's Month, Year and All
// time, and the calendar year and month.
const DEFAULT_KINDS: readonly TimeframeKind[] = [
  "last-30-days",
  "last-365-days",
  "all-time",
  "year",
  "month",
];

// GuestAccessCard: what guests may see (ADR-0014, ADR-0015), saved together in one request, in four groups (owner,
// review of PR #12; ADR-0034): the overview's periods, its calendar periods, what guests may open in Rewind, and the
// revealing details, each its own toggle (the heatmap, the top 25). The admin always sees everything. The server enforces it; this only chooses.
export function GuestAccessCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [chosen, setChosen] = useState<Set<TimeframeKind>>(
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
      timeframes: TIMEFRAME_KINDS.map(([k]) => k).filter((k) => chosen.has(k)),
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
        <Periods
          id="guest-overview"
          legend="Overview periods"
          hint="Day, Week, Month and Year are the last 24 hours, 7, 30 and 365 days."
          choices={OVERVIEW}
          chosen={chosen}
          disabled={!settings}
          onToggle={toggle}
        >
          <p className="text-warning min-h-5 text-sm">
            {!OVERVIEW.some(([k]) => chosen.has(k)) && "Guests see no statistics on the overview."}
          </p>
        </Periods>
        <Periods
          id="guest-calendar"
          legend="Overview: calendar periods"
          help={<CalendarHelp disabled={!settings} />}
          hint="Any calendar year, month, week or day, however far back: how far guests may go back in Rewind doesn't apply here. The overview has no control for these periods, but Cassetta's API answers them."
          choices={CALENDAR}
          chosen={chosen}
          disabled={!settings}
          onToggle={toggle}
        />
        <p className="text-muted text-[0.8125rem]">
          Turning off Day removes that period for guests, but a single day&apos;s activity can still
          be worked out by comparing other periods.
        </p>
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

// Periods is a group of period checkboxes under its legend, with a help button if it has one, and its hint.
function Periods({
  id,
  legend,
  help,
  hint,
  choices,
  chosen,
  disabled,
  onToggle,
  children,
}: {
  id: string;
  legend: string;
  help?: ReactNode;
  hint: string;
  choices: readonly Choice[];
  chosen: Set<TimeframeKind>;
  disabled: boolean;
  onToggle: (kind: TimeframeKind, on: boolean) => void;
  children?: ReactNode;
}) {
  return (
    // Named by the legend's text alone, without the help button's.
    <fieldset
      className="flex flex-col gap-1"
      aria-labelledby={`${id}-legend`}
      aria-describedby={`${id}-hint`}
    >
      <legend className="text-sm font-medium">
        <span className="flex items-center gap-1">
          <span id={`${id}-legend`}>{legend}</span>
          {help}
        </span>
      </legend>
      <p id={`${id}-hint`} className="text-muted mb-2 text-[0.8125rem]">
        {hint}
      </p>
      {choices.map(([kind, label, choiceHint]) => (
        <CheckboxField
          key={kind}
          label={label}
          hint={choiceHint}
          checked={chosen.has(kind)}
          disabled={disabled}
          onChange={(e) => {
            onToggle(kind, e.target.checked);
          }}
        />
      ))}
      {children}
    </fieldset>
  );
}
