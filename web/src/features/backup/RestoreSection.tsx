import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { useNavigate } from "react-router";

import { restoreKey, useRestore } from "../../api/backup";
import type { Schemas } from "../../api/client";
import { FormDialog } from "../../components/Dialog";
import { Button, CardPart } from "../../components/ui";
import { DownloadBackup } from "./BackupSection";
import { RestoreForm } from "./RestoreForm";
import { RestoreStatus } from "./RestoreStatus";

// RestoreSection replaces everything with a backup (ADR-0019), in Settings › Data.
export function RestoreSection({ pollMs = 1000 }: { pollMs?: number }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const running = useRestore(pollMs).data?.status === "running";
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(false);
  const close = useCallback(() => {
    setOpen(false);
    setChosen(false);
  }, []);
  function started(restore: Schemas["Restore"]) {
    client.setQueryData(restoreKey, restore);
    void navigate({ search: "" }, { replace: true }); // the import it may name goes with the replaced database
    close();
  }
  return (
    <CardPart title="Restore" id="restore">
      <p className="text-muted text-sm">
        Put a backup back, also one made on another server. It replaces everything stored here.
      </p>
      <div>
        <Button
          disabled={running}
          onClick={() => {
            setOpen(true);
          }}
        >
          Restore a backup…
        </Button>
      </div>
      <RestoreStatus pollMs={pollMs} />
      {open && (
        <FormDialog title="Restore a backup" onClose={close} keep={chosen}>
          <div className="mb-4 flex flex-col gap-3 text-sm">
            <p>
              The restore <strong>replaces everything</strong>: the account, every listen, the
              settings and the sync history. What isn't in the backup is gone from Cassetta. You
              stay signed in.
            </p>
            <p className="text-muted">
              The replaced database is kept on the server as before-restore.db, until the next
              restore. A backup of what is here now is safer:
            </p>
            <DownloadBackup />
          </div>
          <RestoreForm replacing onFile={setChosen} onCancel={close} onStarted={started} />
        </FormDialog>
      )}
    </CardPart>
  );
}
