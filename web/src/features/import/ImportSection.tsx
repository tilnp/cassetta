import { useState, type ReactNode, type SubmitEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { ApiError } from "../../api/errors";
import { useImportJob } from "../../api/imports";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { fieldErrors, problemType } from "../../api/problems";
import { useZipUpload } from "../../api/upload";
import { FormMessage } from "../../components/form";
import { Button } from "../../components/ui";
import { Progress, UploadProgress, ZipField } from "../../components/upload";
import { ErrorView } from "../../components/ViewState";
import { formatCount, formatWait } from "../../format";
import { SetupFirst } from "../setup/SetupFirst";

type Job = Schemas["ImportJob"];

const REJECTIONS: [keyof Schemas["Rejections"], string][] = [
  ["malformed", "Malformed"],
  ["missingMsid", "No recording MSID"],
  ["fractionalListenedAt", "Fractional listen time"],
  ["invalidListenedAt", "Missing or invalid listen time"],
  ["blankArtistName", "No artist name"],
  ["blankTrackName", "No track name"],
];

const JOB_ERRORS: Record<Schemas["ImportError"], string> = {
  invalidArchive: "The archive is damaged, truncated, unsafe or nested; nothing was imported.",
  tooLarge:
    "The export is over a size limit (1 GiB per file, 4 GiB in all, uncompressed); nothing was imported.",
  lineTooLong: "A line of the export is over 1 MiB; nothing was imported.",
  tooManyMalformed: "More than 1,000 lines are malformed; nothing was imported.",
  interrupted: "The server stopped while it ran. Import the export again to complete it.",
  internal:
    "Something went wrong (the server log has the details). Import the export again to complete it.",
};

function isMismatch(error: unknown): boolean {
  return problemType(error) === "username-mismatch";
}

function uploadFailure(error: unknown, admin: boolean): ReactNode {
  if (!(error instanceof ApiError)) return genericFailure(error, admin);
  switch (error.status) {
    case 400: {
      const rule = fieldErrors(error).get("");
      if (rule === "zip")
        return "This isn't a zip archive. Upload the export zip as ListenBrainz gave it.";
      if (rule === "archive") return "The zip is damaged, truncated or unsupported.";
      if (rule === "export")
        return "This zip isn't a ListenBrainz export (it has no user.json naming a user).";
      if (rule === "read") return "The upload broke off. Try again.";
      break;
    }
    case 409: {
      const type = problemType(error);
      if (type === "job-running")
        return "Another upload, import or sync is running. Try again when it ends.";
      if (type === "setup-required") return <SetupFirst />;
      if (type === "account-changed")
        return "The ListenBrainz account changed during the upload. Upload the export again.";
      break;
    }
    case 413:
      return "The file is over 1 GiB, the upload limit.";
    case 415:
      return "This isn't a zip archive. Upload the export zip as ListenBrainz gave it.";
    case 429:
      return error.retryAfter === undefined
        ? "Too many uploads. Try again later."
        : `Too many uploads. Try again in ${formatWait(error.retryAfter)}.`;
  }
  return genericFailure(error, admin);
}

// Part is a titled part of the Data section (a region of its own, as the cards are).
function Part({ title, id, children }: { title: string; id: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="border-border flex flex-col gap-2 border-t pt-4">
      <h3 id={id} className="text-sm font-semibold">
        {title}
      </h3>
      {children}
    </section>
  );
}

function JobView({ job }: { job: Job }) {
  if (job.status === "queued" || job.status === "running") {
    const fraction = job.total ? job.listens / job.total : undefined;
    return (
      <Part title="Importing" id="import-running">
        <div aria-live="polite" className="flex flex-col gap-2">
          <Progress
            label="Import progress"
            value={fraction}
            text={
              job.total === null
                ? "Reading the export to check it before anything is stored…"
                : `${formatCount(job.listens)} of ${formatCount(job.total)} listens`
            }
          />
        </div>
      </Part>
    );
  }
  if (job.status === "failed") {
    return (
      <div role="alert" className="border-border flex flex-col gap-2 border-t pt-4">
        <p className="font-semibold">The import failed</p>
        <p className="text-muted">{job.error ? JOB_ERRORS[job.error] : JOB_ERRORS.internal}</p>
        {job.inserted > 0 && (
          <p className="text-muted text-sm">
            {formatCount(job.inserted)} new listens were stored before it failed.
          </p>
        )}
      </div>
    );
  }
  const rejected = REJECTIONS.filter(([k]) => job.rejected[k] > 0);
  return (
    <Part title="Import finished" id="import-finished">
      <dl className="grid max-w-md grid-cols-[1fr_auto] gap-x-6 gap-y-1">
        <dt>New listens</dt>
        <dd className="text-right font-semibold tabular-nums">{formatCount(job.inserted)}</dd>
        <dt>Already stored</dt>
        <dd className="text-right tabular-nums">{formatCount(job.duplicates)}</dd>
        {rejected.map(([k, label]) => (
          <div key={k} className="contents">
            <dt className="text-muted">{label}</dt>
            <dd className="text-muted text-right tabular-nums">{formatCount(job.rejected[k])}</dd>
          </div>
        ))}
      </dl>
      {rejected.length > 0 && (
        <p className="text-muted mt-2 text-sm">
          Rejected listens aren't stored (they can't be identified).
        </p>
      )}
      <p className="mt-4">
        <Link to="/" className="text-accent underline underline-offset-2">
          See the overview
        </Link>
      </p>
    </Part>
  );
}

// ImportSection: upload a ListenBrainz export (ADR-0018) and follow its import, in Settings › Data (owner, PR #11).
// The job id is in the address (/settings/data?job=N), so a reload keeps following it.
export function ImportSection({ pollMs = 1000 }: { pollMs?: number }) {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const raw = params.get("job");
  const jobId = raw !== null && /^[1-9]\d{0,17}$/.test(raw) ? Number(raw) : undefined;
  const job = useImportJob(jobId, pollMs);
  const admin = useIsAdmin();
  const [file, setFile] = useState<File | null>(null);
  const upload = useZipUpload("/api/imports");
  const { progress, error } = upload;

  function start(confirm: boolean) {
    if (!file) return;
    void upload.start(file, confirm ? ["confirmUsernameMismatch"] : [], (started) => {
      void navigate({ search: `?job=${String(started.id)}` }, { replace: true });
    });
  }

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    start(false);
  }

  const uploading = progress !== null;
  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={submit} className="flex flex-col gap-4">
        <p className="text-muted text-sm">
          Download your export from ListenBrainz (Settings, Export data) and upload the zip as it
          is. Importing the same export again adds only what is new.
        </p>
        <ZipField
          id="import-file"
          label="ListenBrainz export (.zip)"
          disabled={uploading}
          onChange={(f) => {
            setFile(f);
            upload.clearError();
          }}
        />
        {uploading && <UploadProgress value={progress} />}
        {error !== null && !isMismatch(error) && (
          <FormMessage>{uploadFailure(error, admin)}</FormMessage>
        )}
        {isMismatch(error) && (
          <div role="alert" className="flex flex-col items-start gap-2">
            <p className="text-warning text-sm">
              This export is of another ListenBrainz user than the account's.
            </p>
            <Button
              onClick={() => {
                start(true);
              }}
            >
              Import it anyway
            </Button>
          </div>
        )}
        <div className="flex gap-2">
          <Button type="submit" variant="primary" disabled={!file || uploading}>
            Import
          </Button>
          {uploading && <Button onClick={upload.cancel}>Cancel</Button>}
        </div>
      </form>
      {jobId !== undefined &&
        (job.isPending ? (
          <p role="status" className="text-muted">
            Loading the import
          </p>
        ) : job.isError ? (
          <ErrorView error={job.error} onRetry={() => void job.refetch()} />
        ) : (
          <JobView job={job.data} />
        ))}
    </div>
  );
}
