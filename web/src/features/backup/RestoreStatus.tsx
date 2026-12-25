import { Link } from "react-router";

import { useRefreshAfterRestore, useRestore } from "../../api/backup";
import type { Schemas } from "../../api/client";
import { useSettings } from "../../api/settings";
import { Progress } from "../../components/upload";
import { ErrorView } from "../../components/ViewState";
import { formatCount, formatDateTime } from "../../format";

const ERRORS: Record<Schemas["RestoreError"], string> = {
  invalidBackup: "The backup is incomplete or damaged.",
  tooLarge: "The backup is over a size limit (8 GiB unpacked).",
  notEnoughSpace:
    "The disk has too little free space: a restore needs about three times the database's size.",
  accountChanged: "The setup was finished meanwhile.",
  interrupted: "The server stopped while it ran.",
  internal: "Something went wrong; the server log has the details.",
};

function Running({ restore }: { restore: Schemas["Restore"] }) {
  const { listens, total } = restore;
  const reading = listens < total;
  return (
    <div aria-live="polite">
      <Progress
        label="Restore progress"
        value={reading ? listens / total : undefined}
        text={
          reading
            ? `${formatCount(listens)} of ${formatCount(total)} listens`
            : "Checking everything before it replaces what is here…"
        }
      />
    </div>
  );
}

function Restored({ restore }: { restore: Schemas["Restore"] }) {
  const settings = useSettings();
  if (settings.isPending) return null; // the times below are in its timezone
  const zone = settings.data?.timezone;
  const at = (iso: string | null) => (iso === null ? "" : formatDateTime(iso, zone));
  return (
    <div role="status" className="flex flex-col gap-2 text-sm">
      <p>
        {at(restore.finishedAt)}: {formatCount(restore.listens)} listens restored from the backup of{" "}
        {at(restore.backupTime)}.
      </p>
      <p>
        <Link to="/" className="text-accent underline underline-offset-2">
          See the overview
        </Link>
      </p>
    </div>
  );
}

// RestoreStatus follows a running restore and shows how the last one ended; nothing when there was none.
export function RestoreStatus({ pollMs = 1000 }: { pollMs?: number }) {
  const query = useRestore(pollMs);
  const restore = query.data;
  useRefreshAfterRestore(restore?.status);
  if (restore === undefined) {
    if (query.isError)
      return <ErrorView error={query.error} onRetry={() => void query.refetch()} />;
    return (
      <p role="status" className="text-muted text-sm">
        Checking for a restore…
      </p>
    );
  }
  switch (restore.status) {
    case "none":
      return null;
    case "running":
      return <Running restore={restore} />;
    case "failed":
      return (
        <div role="alert" className="flex flex-col gap-1">
          <p className="font-semibold">The restore failed</p>
          <p className="text-muted text-sm">
            {ERRORS[restore.error ?? "internal"]} Nothing was changed.
          </p>
        </div>
      );
    case "ok":
      return <Restored restore={restore} />;
  }
}
