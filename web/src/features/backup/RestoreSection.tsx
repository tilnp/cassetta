import { useCallback, useState } from "react";

import { FormDialog } from "../../components/Dialog";
import { Button, CardPart } from "../../components/ui";
import { DownloadBackup } from "./BackupSection";
import { RestoreForm } from "./RestoreForm";

// RestoreSection replaces everything with a backup (ADR-0019), in Settings › Data.
export function RestoreSection() {
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(false);
  const close = useCallback(() => {
    setOpen(false);
    setChosen(false);
  }, []);
  return (
    <CardPart title="Restore" id="restore">
      <p className="text-muted text-sm">
        Put a backup back, also one made on another server. It replaces everything stored here.
      </p>
      <div>
        <Button
          onClick={() => {
            setOpen(true);
          }}
        >
          Restore a backup…
        </Button>
      </div>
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
          <RestoreForm replacing onFile={setChosen} onCancel={close} onStarted={close} />
        </FormDialog>
      )}
    </CardPart>
  );
}
