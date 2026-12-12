import type { Problem, Schemas } from "./client";
import { ApiError, NetworkError } from "./errors";
import { CSRF_HEADER } from "./client";

// The server's upload cap (ADR-0018): a larger file is refused before it is sent.
export const MAX_UPLOAD_BYTES = 2 ** 30;

export interface Upload {
  done: Promise<Schemas["ImportJob"]>;
  abort: () => void;
}

function problemOf(text: string): Problem | undefined {
  try {
    const v = JSON.parse(text) as unknown;
    if (typeof v === "object" && v !== null && typeof (v as Problem).status === "number")
      return v as Problem;
  } catch {
    // not JSON: no problem to keep
  }
  return undefined;
}

// uploadExport sends a ListenBrainz export zip to POST /api/imports with XMLHttpRequest, the one browser API that
// reports upload progress, and fails like call() does: an ApiError or a NetworkError.
export function uploadExport(
  file: File,
  confirmUsernameMismatch: boolean,
  onProgress: (fraction: number) => void,
): Upload {
  const xhr = new XMLHttpRequest();
  const done = new Promise<Schemas["ImportJob"]>((resolve, reject) => {
    xhr.open(
      "POST",
      confirmUsernameMismatch ? "/api/imports?confirmUsernameMismatch=true" : "/api/imports",
    );
    xhr.setRequestHeader("Content-Type", "application/zip");
    xhr.setRequestHeader(CSRF_HEADER, "1");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
    };
    xhr.onload = () => {
      if (xhr.status === 202) {
        try {
          resolve(JSON.parse(xhr.responseText) as Schemas["ImportJob"]);
        } catch {
          reject(new ApiError(xhr.status, undefined, undefined));
        }
        return;
      }
      const ra = xhr.getResponseHeader("Retry-After");
      const retryAfter = ra !== null && /^\d+$/.test(ra) ? Number(ra) : undefined;
      reject(new ApiError(xhr.status, problemOf(xhr.responseText), retryAfter));
    };
    xhr.onerror = () => {
      reject(new NetworkError());
    };
    xhr.onabort = () => {
      reject(new DOMException("upload canceled", "AbortError"));
    };
    xhr.send(file);
  });
  return {
    done,
    abort: () => {
      xhr.abort();
    },
  };
}
