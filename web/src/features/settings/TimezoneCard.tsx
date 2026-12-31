import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { ApiError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { fieldErrors } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { useSetTimezone, useSettings } from "../../api/settings";
import { FormMessage, SelectField } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { viewerKey } from "../../api/viewer";
import { useChoices } from "./useChoices";

// zones are those the browser lists, with the given ones, which it may not know.
function zones(...given: string[]): string[] {
  return [...new Set(["UTC", ...Intl.supportedValuesOf("timeZone"), ...given])].sort();
}

function RebuildStatus({ rebuild }: { rebuild: Schemas["TimezoneRebuild"] | undefined }) {
  if (!rebuild || rebuild.state === "idle" || !rebuild.zone) return null;
  switch (rebuild.state) {
    case "running":
      return <span>Rebuilding local times for {rebuild.zone}…</span>;
    case "ok":
      return <span className="text-success">Timezone set to {rebuild.zone}.</span>;
    case "failed":
      return (
        <span className="text-danger">
          The change to {rebuild.zone} failed; the old zone stays.
        </span>
      );
  }
}

// TimezoneCard: the zone statistics are computed in (ADR-0014). A change rebuilds every listen's local time in the
// background under the job lock; the card follows it through GET /api/settings.
export function TimezoneCard({
  settings,
  pollMs = 1000,
}: {
  settings?: Schemas["Settings"] | undefined;
  pollMs?: number;
}) {
  const live = useSettings(pollMs);
  const current = live.data ?? settings;
  const stored = current?.timezone ?? "UTC";
  const change = useSetTimezone();
  const admin = useIsAdmin();
  const client = useQueryClient();
  const rebuild = current?.timezoneRebuild;

  // A finished rebuild changed every local day: refetch the statistics.
  const wasRunning = useRef(false);
  const running = rebuild?.state === "running";
  // An accepted change is stored only when its rebuild is done: until then, and after one that failed, the zone sent stays a choice.
  const { values, choose, saving } = useChoices(
    { timezone: stored },
    change.isPending || running,
    running && rebuild.zone ? { timezone: rebuild.zone } : undefined,
  );
  const zone = values.timezone;
  const options = useMemo(() => zones(stored, zone), [stored, zone]);
  useEffect(() => {
    if (wasRunning.current && !running) {
      void client.invalidateQueries({ queryKey: ["stats"] });
      void client.invalidateQueries({ queryKey: viewerKey });
    }
    wasRunning.current = running;
  }, [running, client]);

  // Once the server tells of a later change, the one sent from here is over. If the page didn't see its end, it follows what is stored.
  const accepted = useRef<{ zone: string; saved: () => void }>(null);
  const rebuildZone = rebuild?.zone;
  useEffect(() => {
    if (running && rebuildZone === accepted.current?.zone) return;
    if (rebuildZone !== accepted.current?.zone) accepted.current?.saved();
    accepted.current = null;
  }, [running, rebuildZone]);

  const zoneError = fieldErrors(change.error).has("/timezone")
    ? "Cassetta doesn't know this zone."
    : undefined;
  const busy = change.error instanceof ApiError && change.error.status === 409;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    const saved = saving();
    change.mutate(zone, {
      onSuccess: () => {
        accepted.current = { zone, saved };
      },
    });
  }

  return (
    <Card title="Timezone" headingId="settings-timezone" geometry="settings-timezone" id="timezone">
      <form onSubmit={submit} className="flex flex-col gap-3">
        <p className="text-muted text-sm">
          Days, weeks and the heatmap follow this zone, for every visitor. Changing it recomputes
          every listen's local time.
        </p>
        <div className="flex flex-wrap items-end gap-3">
          <SelectField
            label="Timezone"
            value={zone}
            error={zoneError}
            disabled={!settings}
            className="min-w-0 flex-1"
            onChange={(e) => {
              choose({ timezone: e.target.value });
            }}
          >
            {options.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </SelectField>
          <Button type="submit" disabled={!settings || change.isPending || running}>
            Change timezone
          </Button>
        </div>
        <div className="min-h-5 text-sm" role="status">
          <RebuildStatus rebuild={rebuild} />
        </div>
        {change.isError && !zoneError && (
          <FormMessage>
            {busy
              ? "Another job is running (an import, a sync or a timezone change). Try again when it ends."
              : genericFailure(change.error, admin)}
          </FormMessage>
        )}
      </form>
    </Card>
  );
}
