import { useCallback, useRef, useState } from "react";
import { useNavigate } from "react-router";

import { useRestore } from "../../api/backup";
import { FormDialog } from "../../components/Dialog";
import { Button, CardPart } from "../../components/ui";
import { DownloadBackup } from "./BackupSection";
import { RestoreForm } from "./RestoreForm";
import { RestoreStatus } from "./RestoreStatus";

// RestoreSection replaces everything with a backup (ADR-0019), in Settings › Data.
export function RestoreSection() {
  const navigate = useNavigate();
  const running = useRestore().data?.status === "running";
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const status = useRef<HTMLDivElement>(null);
  // Once a restore runs, the button is disabled and can't take the focus.
  const started = useRef(false);
  const returnFocus = useCallback(() => {
    // The page stays where it is, but a restore that has started must be seen.
    if (started.current) status.current?.focus();
    else opener.current?.focus({ preventScroll: true });
  }, []);
  const close = useCallback(() => {
    setOpen(false);
    setChosen(false);
  }, []);
  function onStarted() {
    void navigate({ search: "" }, { replace: true }); // the import it may name goes with the replaced database
    started.current = true;
    close();
  }
  return (
    <CardPart title="Restore" id="restore">
      <p className="text-muted text-sm">
        Put a backup back, also one made on another server. It replaces everything stored here.
      </p>
      <div>
        <Button
          ref={opener}
          disabled={running}
          onClick={() => {
            started.current = false;
            setOpen(true);
          }}
        >
          Restore a backup…
        </Button>
      </div>
      {/* Scrolled to clear of the phone's navigation. */}
      <div ref={status} tabIndex={-1} className="scroll-mb-20 md:scroll-mb-4">
        <RestoreStatus />
      </div>
      {open && (
        <FormDialog
          title="Restore a backup"
          onClose={close}
          keep={chosen}
          returnFocus={returnFocus}
        >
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
          <RestoreForm replacing onFile={setChosen} onCancel={close} onStarted={onStarted} />
        </FormDialog>
      )}
    </CardPart>
  );
}
