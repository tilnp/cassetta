import type { ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { ApiError, NetworkError } from "../../api/errors";
import { problemType } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { useStartSync, useSyncs } from "../../api/syncs";
import { FormMessage } from "../../components/form";
import { Button, Card, Skeleton } from "../../components/ui";
import { ErrorView } from "../../components/ViewState";
import { formatCount, formatDateTime, formatWait } from "../../format";
import { SetupFirst } from "../setup/SetupFirst";

type Run = Schemas["SyncRun"];

const MODES: Record<Run["mode"], string> = {
  incremental: "Incremental",
  full: "Full",
  range: "Range",
};

const ERRORS: Record<Schemas["SyncError"], string> = {
  unreachable: "ListenBrainz couldn't be reached.",
  rateLimited: "ListenBrainz kept answering “too many requests”.",
  upstream: "ListenBrainz sent something other than listens. Try again later.",
  userNotFound: "ListenBrainz doesn't know the account's username.",
  vanishedGuard: "It would have removed too many listens, so nothing changed.",
  countMismatch: "The listens didn't add up after the swap, so nothing changed.",
  interrupted: "The server stopped while it ran.",
  internal: "Something went wrong; the server log has the details.",
};

const STATUS: Record<Run["status"], [string, string]> = {
  running: ["Running", "text-accent"],
  ok: ["OK", "text-success"],
  failed: ["Failed", "text-danger"],
  skipped: ["Skipped", "text-muted"],
};

function RunItem({ run, zone }: { run: Run; zone: string | undefined }) {
  const [label, color] = STATUS[run.status];
  const rec = run.reconciliation;
  // A failed run removed nothing: its count is what the vanished-listens guard refused to remove (ADR-0017).
  const refused = run.status === "failed" && run.vanished > 0;
  return (
    <li className="border-border flex flex-col gap-1 border-t py-3 first:border-t-0">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className={`font-semibold ${color}`}>{label}</span>
        <span>{MODES[run.mode]}</span>
        <time dateTime={run.startedAt} className="text-muted text-sm">
          {formatDateTime(run.startedAt, zone)}
        </time>
      </div>
      {run.status !== "skipped" && (
        <p className="text-muted text-sm tabular-nums">
          {formatCount(run.fetched)} fetched · {formatCount(run.inserted)} new ·{" "}
          {formatCount(run.updated)} updated · {formatCount(run.vanished)}{" "}
          {refused ? "would have been removed" : "removed"}
        </p>
      )}
      {run.status === "skipped" && (
        <p className="text-muted text-sm">Skipped: another job was running.</p>
      )}
      {run.status === "failed" && run.error && (
        <p className="text-danger text-sm">Failed: {ERRORS[run.error]}</p>
      )}
      {rec?.mismatch && (
        <p className="text-warning text-sm">
          Fewer listens here ({formatCount(rec.localCount)}) than ListenBrainz counts (
          {formatCount(rec.lbCount)}): check the account.
        </p>
      )}
      {rec && !rec.mismatch && rec.lbBehind > 0 && (
        <p className="text-muted text-sm">
          ListenBrainz's count is {formatCount(rec.lbBehind)} behind; it catches up on its own.
        </p>
      )}
    </li>
  );
}

function startFailure(error: unknown, admin: boolean): ReactNode {
  if (error instanceof NetworkError)
    return "Can't reach Cassetta. Check your connection and try again.";
  if (error instanceof ApiError) {
    const type = problemType(error);
    if (type === "setup-required") return <SetupFirst />;
    if (type === "job-running")
      return "Another job is running (an import, a sync or a timezone change). Try again when it ends.";
    if (error.status === 429)
      return error.retryAfter === undefined
        ? "Too many manual syncs. Try again later."
        : `Too many manual syncs. Try again in ${formatWait(error.retryAfter)}.`;
    if (admin && error.problem?.requestId)
      return `Something went wrong (request id ${error.problem.requestId}).`;
  }
  return "Something went wrong.";
}

interface Props {
  settings?: Schemas["Settings"] | undefined;
  pollMs?: number;
}

// SyncCard: start a sync, and the latest runs (ADR-0017); the schedule is a page of its own (ScheduleCard). Its
// controls have a fixed layout (data-geometry); the run list's length is unknown while it loads, so it comes last.
export function SyncCard({ settings, pollMs = 2000 }: Props) {
  const syncs = useSyncs(pollMs);
  const admin = useIsAdmin();
  const start = useStartSync();
  const zone = settings?.timezone;
  // "Started" is said until the list shows how the run it started went, or only newer runs, which pushed it off. A list
  // that hasn't got to the run yet (asking again failed) doesn't take the confirmation away.
  const list = syncs.data?.syncs ?? [];
  const id = start.data?.id;
  const underway =
    id !== undefined && !list.some((r) => r.id > id || (r.id === id && r.status !== "running"));
  return (
    <Card title="Sync with ListenBrainz" headingId="settings-sync" id="sync">
      <div data-geometry="settings-sync-controls" className="flex flex-col gap-3">
        <p className="text-muted text-sm">
          A sync fetches the listens submitted since the last one (a week back, to catch late ones).
          A full sync fetches the whole history, one page a second, and removes listens ListenBrainz
          no longer has.
        </p>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="primary"
            disabled={!settings || start.isPending}
            onClick={() => {
              start.mutate("incremental");
            }}
          >
            Sync new listens
          </Button>
          <Button
            disabled={!settings || start.isPending}
            onClick={() => {
              start.mutate("full");
            }}
          >
            Full sync
          </Button>
        </div>
        <div className="min-h-5 text-sm" aria-live="polite">
          {underway && <span role="status">Sync started.</span>}
        </div>
        {start.isError && <FormMessage>{startFailure(start.error, admin)}</FormMessage>}
      </div>
      <h3 className="mt-4 text-base font-semibold" id="settings-sync-runs">
        Latest syncs
      </h3>
      {syncs.isPending ? (
        <div aria-busy="true" className="py-3">
          <span role="status" className="sr-only">
            Loading the latest syncs
          </span>
          <Skeleton className="h-5 w-64" />
        </div>
      ) : syncs.isError ? (
        <ErrorView error={syncs.error} onRetry={() => void syncs.refetch()} />
      ) : syncs.data.syncs.length === 0 ? (
        <p className="text-muted py-3 text-sm">No syncs yet.</p>
      ) : (
        <ul aria-labelledby="settings-sync-runs">
          {syncs.data.syncs.map((run) => (
            <RunItem key={run.id} run={run} zone={zone} />
          ))}
        </ul>
      )}
    </Card>
  );
}
