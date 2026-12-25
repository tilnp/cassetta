import type { ReactNode } from "react";

import { useDownloadBackup } from "../../api/backup";
import { ApiError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSetupStatus } from "../../api/setup";
import { FormMessage } from "../../components/form";
import { Button, CardPart } from "../../components/ui";
import { SetupFirst } from "../setup/SetupFirst";

// DownloadBackup is the button that downloads a backup, and what came of it.
export function DownloadBackup() {
  const download = useDownloadBackup();
  const admin = useIsAdmin();
  const setup = useSetupStatus(admin);

  function failure(error: unknown): ReactNode {
    if (!(error instanceof ApiError) || error.status !== 409) return genericFailure(error, admin);
    // A HEAD's answer has no body, so no problem type: without an account there is nothing to back up.
    if (setup.data?.complete === false) return <SetupFirst />;
    return "Another backup is being downloaded. Try again when it ends.";
  }

  return (
    <div className="flex flex-col items-start gap-2">
      <Button
        disabled={download.isPending}
        onClick={() => {
          download.mutate();
        }}
      >
        Download a backup
      </Button>
      {download.isSuccess && (
        <p role="status" className="text-muted text-sm">
          The download has started. If your browser says it failed, download it again: a part of a
          backup can't be restored.
        </p>
      )}
      {download.isError && <FormMessage>{failure(download.error)}</FormMessage>}
    </div>
  );
}

// BackupSection downloads everything Cassetta can't derive again (ADR-0019), in Settings › Data.
export function BackupSection() {
  return (
    <CardPart title="Backup" id="backup">
      <p className="text-muted text-sm">
        A zip with your listens, your settings and the sync history. It holds no password, but your
        whole listening history: keep it as private as that is to you.
      </p>
      <DownloadBackup />
    </CardPart>
  );
}
