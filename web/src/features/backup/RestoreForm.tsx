import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type ReactNode, type SubmitEvent } from "react";

import { askForStarted, restoreStarted } from "../../api/backup";
import { ApiError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { fieldErrors, problemType } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { useZipUpload } from "../../api/upload";
import { FormMessage, TextField } from "../../components/form";
import { Button } from "../../components/ui";
import { UploadProgress, uploadRefusal, ZipField } from "../../components/upload";

const HAS_ACCOUNT = "Cassetta has an account now. Restore the backup in Settings › Data.";

function restoreFailure(error: unknown, admin: boolean, replacing: boolean): string {
  switch (problemType(error)) {
    case "backup-too-new":
      return "This backup was made by a newer version of Cassetta. Update Cassetta, then restore it.";
    case "not-enough-space":
      return "The disk has too little free space: a restore needs up to four times the database's size.";
    case "job-running":
      return "Another upload or job is running. Try again when it ends.";
    case "account-changed":
      return replacing
        ? "The ListenBrainz account changed during the upload. Upload the backup again."
        : HAS_ACCOUNT;
  }
  if (fieldErrors(error).get("") === "backup")
    return "This zip isn't a backup of Cassetta, or it is damaged.";
  if (error instanceof ApiError && fieldErrors(error).has("confirmReplace")) return HAS_ACCOUNT;
  return (
    uploadRefusal(error, "a backup's zip as you downloaded it") ?? genericFailure(error, admin)
  );
}

// RestoreForm uploads a backup that replaces everything (ADR-0019). replacing: there is something to lose, so the word
// is typed first; without an account (first-run setup) there is nothing.
export function RestoreForm({
  replacing,
  onStarted,
  onFile,
  onCancel,
}: {
  replacing: boolean;
  onStarted?: () => void;
  onFile?: (chosen: boolean) => void;
  onCancel?: () => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const client = useQueryClient();
  const [word, setWord] = useState("");
  const upload = useZipUpload("/api/restore");
  const admin = useIsAdmin();
  const { progress, error } = upload;
  const uploading = progress !== null;
  const ready = file !== null && (!replacing || word === "replace");
  const mismatch = problemType(error) === "username-mismatch";
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  function start(anotherUser: boolean) {
    if (!ready) return;
    const confirm = replacing ? ["confirmReplace"] : [];
    if (anotherUser) confirm.push("confirmUsernameMismatch");
    let started = false;
    void upload
      .start(file, confirm, (restore) => {
        started = true;
        restoreStarted(client, restore);
        onStarted?.();
      })
      .then(async () => {
        if (!started && (await askForStarted(client)) && mounted.current) onStarted?.();
      });
  }

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    start(false);
  }

  let failure: ReactNode = null;
  if (mismatch)
    failure = (
      <div role="alert" className="flex flex-col items-start gap-2">
        <p className="text-warning text-sm">
          This backup is of another ListenBrainz user than the account's.
        </p>
        <Button
          variant="danger"
          disabled={!ready}
          onClick={() => {
            start(true);
          }}
        >
          Replace the account too
        </Button>
      </div>
    );
  else if (error !== null)
    failure = <FormMessage>{restoreFailure(error, admin, replacing)}</FormMessage>;

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <ZipField
        id="restore-file"
        label="Backup (.zip)"
        disabled={uploading}
        onChange={(f) => {
          setFile(f);
          onFile?.(f !== null);
          upload.clearError();
        }}
      />
      {replacing && (
        <TextField
          label="Type “replace” to confirm"
          name="confirm"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          disabled={uploading}
          value={word}
          onChange={(e) => {
            setWord(e.target.value);
          }}
        />
      )}
      {uploading && <UploadProgress value={progress} />}
      {failure}
      <div className="flex flex-wrap justify-end gap-2">
        {(uploading || onCancel) && (
          <Button onClick={uploading ? upload.cancel : onCancel}>Cancel</Button>
        )}
        <Button
          type="submit"
          variant={replacing ? "danger" : "primary"}
          disabled={!ready || uploading}
        >
          {replacing ? "Replace everything" : "Restore"}
        </Button>
      </div>
    </form>
  );
}
