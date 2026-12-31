import { ApiError } from "../api/errors";
import { fieldErrors } from "../api/problems";
import { formatWait } from "../format";
import { TrayInIcon } from "./icons";

// uploadRefusal explains why the server refused a zip, whatever it should have held; undefined for what isn't about the
// upload itself. right names the file to upload.
export function uploadRefusal(error: unknown, right: string): string | undefined {
  if (!(error instanceof ApiError)) return undefined;
  switch (error.status) {
    case 400:
      switch (fieldErrors(error).get("")) {
        case "zip":
          return `This isn't a zip archive. Upload ${right}.`;
        case "archive":
          return "The zip is damaged, truncated or unsupported.";
        case "read":
          return "The upload broke off. Try again.";
      }
      return undefined;
    case 413:
      return "The file is over 1 GiB, the upload limit.";
    case 415:
      return `This isn't a zip archive. Upload ${right}.`;
    case 429:
      return error.retryAfter === undefined
        ? "Too many uploads. Try again later."
        : `Too many uploads. Try again in ${formatWait(error.retryAfter)}.`;
  }
  return undefined;
}

// Progress is a bar with its state in words; without a value (nothing to measure yet) it pulses.
export function Progress({
  label,
  value,
  text,
}: {
  label: string;
  value: number | undefined;
  text: string;
}) {
  const pct = value === undefined ? undefined : Math.round(value * 100);
  return (
    <div className="flex flex-col gap-1">
      <div
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct}
        className="bg-surface-2 h-1.5 overflow-hidden rounded-[0.1875rem]"
      >
        <div
          className={`bg-accent h-full ${pct === undefined ? "w-1/3 animate-pulse" : ""}`}
          style={pct === undefined ? undefined : { width: `${String(pct)}%` }}
        />
      </div>
      <p className="text-muted text-sm tabular-nums">{text}</p>
    </div>
  );
}

// UploadProgress is how far an upload is (0 to 1). While it is there no keyboard shortcut works (shortcuts/rules.ts).
export function UploadProgress({ value }: { value: number }) {
  return (
    <div aria-live="polite" data-no-shortcuts>
      <Progress
        label="Upload progress"
        value={value}
        text={`Uploading… ${String(Math.round(value * 100))} %`}
      />
    </div>
  );
}

// ZipField is where a form takes its zip: a ListenBrainz export or a backup.
export function ZipField({
  id,
  label,
  disabled,
  onChange,
}: {
  id: string;
  label: string;
  disabled: boolean;
  onChange: (file: File | null) => void;
}) {
  return (
    <div className="border-control-border bg-bg flex flex-col items-start gap-2 rounded-lg border border-dashed p-5">
      <TrayInIcon size={24} className="text-muted" />
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <input
        id={id}
        type="file"
        accept=".zip,application/zip"
        disabled={disabled}
        className="file:border-control-border file:bg-surface file:text-fg max-w-full text-sm file:mr-3 file:min-h-9 file:rounded-md file:border file:px-3 file:py-1.5 file:font-medium"
        onChange={(e) => {
          onChange(e.target.files?.[0] ?? null);
        }}
      />
      <p className="text-muted text-[0.8125rem]">A zip of at most 1 GiB.</p>
    </div>
  );
}
