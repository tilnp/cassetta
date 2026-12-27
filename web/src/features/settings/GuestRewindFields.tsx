import { Link } from "react-router";

import { CheckboxField, TextField } from "../../components/form";
import { ListeningHabitsHelp, SingleDaysHelp } from "./guestHelp";
import {
  finerReachesFurther,
  REWIND_KINDS,
  type KindDraft,
  type RewindDraft,
  type RewindKind,
} from "./guestRewind";

// GuestRewindFields: what guests may open in Rewind (docs/design.md, Guest access; ADR-0034). Each kind is on or
// off and reaches a number of periods back, or to the first listen; then the two revealing details of its cards. habitsOff: both cards of the
// listening habits are off for everyone (Settings › Rewind). The
// browser refuses a number out of range when the form is submitted.
export function GuestRewindFields({
  value,
  habitsOff,
  disabled,
  onChange,
}: {
  value: RewindDraft;
  habitsOff: boolean;
  disabled: boolean;
  onChange: (next: RewindDraft) => void;
}) {
  const setKind = (kind: RewindKind, change: Partial<KindDraft>) => {
    onChange({ ...value, [kind]: { ...value[kind], ...change } });
  };
  return (
    <fieldset className="flex flex-col gap-1" aria-describedby="guest-rewind-hint">
      <legend className="text-sm font-medium">Rewind</legend>
      <p id="guest-rewind-hint" className="text-muted mb-2 text-[0.8125rem]">
        The newest period that is over, and as many before it as you choose; 0 is only the newest
        one. A year opens on 25 December.
      </p>
      {REWIND_KINDS.map(({ kind, label, back, every }) => {
        const { enabled, unlimited, lookback } = value[kind];
        return (
          <div key={kind} className="mb-2 flex flex-wrap items-end gap-x-3 gap-y-1">
            <CheckboxField
              label={label}
              className="min-h-10 w-20 md:min-h-9"
              checked={enabled}
              disabled={disabled}
              onChange={(e) => {
                setKind(kind, { enabled: e.target.checked });
              }}
            />
            <TextField
              label={back}
              className="w-20 md:w-28"
              type="number"
              inputMode="numeric"
              required
              min={0}
              max={999}
              step={1}
              value={lookback}
              disabled={disabled || !enabled || unlimited}
              onChange={(e) => {
                setKind(kind, { lookback: e.target.value });
              }}
            />
            <CheckboxField
              label={every}
              className="min-h-10 md:min-h-9"
              checked={unlimited}
              disabled={disabled || !enabled}
              onChange={(e) => {
                setKind(kind, { unlimited: e.target.checked });
              }}
            />
          </div>
        );
      })}
      <p className="text-warning min-h-5 text-sm">
        {finerReachesFurther(value) &&
          "A shorter period reaches further back than a longer one, so guests can work out most of a longer period they can't open."}
      </p>
      <CheckboxField
        label="All time"
        checked={value.allTime}
        disabled={disabled}
        onChange={(e) => {
          onChange({ ...value, allTime: e.target.checked });
        }}
      />
      <CheckboxField
        label="Single days"
        help={<SingleDaysHelp disabled={disabled} />}
        hint="Plays per day, the top days, the longest streak, and exact dates. Turning it off hides these views, not every way to work out a single day."
        checked={value.singleDays}
        disabled={disabled}
        onChange={(e) => {
          onChange({ ...value, singleDays: e.target.checked });
        }}
      />
      <CheckboxField
        label="Listening habits"
        help={<ListeningHabitsHelp disabled={disabled} />}
        hint={
          <>
            Plays per hour and per weekday.
            {habitsOff && (
              <>
                {" Both cards are switched off in "}
                <Link to="/settings/rewind" className="text-accent underline underline-offset-2">
                  Rewind
                </Link>
                , so guests see neither.
              </>
            )}
          </>
        }
        checked={value.listeningHabits}
        disabled={disabled}
        onChange={(e) => {
          onChange({ ...value, listeningHabits: e.target.checked });
        }}
      />
    </fieldset>
  );
}
