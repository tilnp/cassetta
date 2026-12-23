import { useState, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { fieldErrors } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { useSaveSchedule } from "../../api/settings";
import { CheckboxField, FormMessage, SelectField } from "../../components/form";
import { Button, Card } from "../../components/ui";

const INTERVALS = [1, 2, 3, 4, 6, 8, 12, 24] as const;
type Interval = (typeof INTERVALS)[number];

// ScheduleForm: whether incremental syncs run on their own, and how often (they align to local midnight, ADR-0017).
export function ScheduleForm({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const stored = settings?.syncSchedule ?? { enabled: true, intervalHours: 6 };
  const [enabled, setEnabled] = useState(stored.enabled);
  const [interval, setIntervalHours] = useState<Interval>(stored.intervalHours);
  // "Saved" describes the choices only until one changes, during the save or after it (as in GuestAccessCard).
  const [changed, setChanged] = useState(false);
  const save = useSaveSchedule();
  const admin = useIsAdmin();
  const errors = fieldErrors(save.error);
  const intervalError = errors.has("/intervalHours")
    ? "Choose one of the listed intervals."
    : undefined;
  const other = save.isError && errors.size === 0;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    setChanged(false);
    save.mutate({ enabled, intervalHours: interval });
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3" aria-label="Sync schedule">
      <div className="flex flex-wrap items-end gap-4">
        <CheckboxField
          label="Sync on a schedule"
          className="min-h-9"
          checked={enabled}
          disabled={!settings}
          onChange={(e) => {
            setChanged(true);
            setEnabled(e.target.checked);
          }}
        />
        <SelectField
          label="Every"
          value={String(interval)}
          disabled={!settings || !enabled}
          error={intervalError}
          onChange={(e) => {
            setChanged(true);
            setIntervalHours(Number(e.target.value) as Interval);
          }}
        >
          {INTERVALS.map((h) => (
            <option key={h} value={h}>
              {h === 1 ? "hour" : `${String(h)} hours`}
            </option>
          ))}
        </SelectField>
        <Button type="submit" disabled={!settings || save.isPending}>
          Save schedule
        </Button>
      </div>
      <div className="min-h-5 text-sm" aria-live="polite">
        {save.isSuccess && !changed && <span role="status">Schedule saved.</span>}
      </div>
      {other && <FormMessage>{genericFailure(save.error, admin)}</FormMessage>}
    </form>
  );
}

// ScheduleCard is the Schedule page's section (docs/design.md, Settings): the form in its card.
export function ScheduleCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  return (
    <Card
      title="Sync schedule"
      headingId="settings-schedule"
      geometry="settings-schedule"
      id="schedule"
    >
      <p className="text-muted mb-3 text-sm">
        Scheduled syncs fetch new listens on their own, starting from local midnight.
      </p>
      <ScheduleForm settings={settings} />
    </Card>
  );
}
