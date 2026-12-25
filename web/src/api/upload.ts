import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";

import { CSRF_HEADER, type Problem, type Schemas } from "./client";
import { ApiError, NetworkError } from "./errors";
import { endSessionOn401 } from "./session";

// The server's upload cap (ADR-0018): a larger file is refused before it is sent.
export const MAX_UPLOAD_BYTES = 2 ** 30;

// Started is what each upload's 202 answers.
interface Started {
  "/api/imports": Schemas["ImportJob"];
  "/api/restore": Schemas["Restore"];
}

interface Upload<T> {
  done: Promise<T>;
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

// uploadZip sends a zip to path (a ListenBrainz export or a backup) with XMLHttpRequest, the one browser API that reports
// upload progress, and fails like call() does: an ApiError or a NetworkError. T is the operation's 202 answer.
function uploadZip<T>(path: string, file: File, onProgress: (fraction: number) => void): Upload<T> {
  const xhr = new XMLHttpRequest();
  const done = new Promise<T>((resolve, reject) => {
    xhr.open("POST", path);
    xhr.setRequestHeader("Content-Type", "application/zip");
    xhr.setRequestHeader(CSRF_HEADER, "1");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
    };
    xhr.onload = () => {
      if (xhr.status === 202) {
        try {
          resolve(JSON.parse(xhr.responseText) as T);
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

// useZipUpload is a form's upload to path: its progress (0 to 1; null when none runs) and its failure. Leaving the page cancels
// it: its answer would otherwise act on a page that is gone (review finding 2).
export function useZipUpload<P extends keyof Started>(path: P) {
  const client = useQueryClient();
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState<unknown>(null);
  const upload = useRef<Upload<Started[P]> | null>(null);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      upload.current?.abort();
    };
  }, []);

  // confirm names the confirmations sent along, the query's parameters that are true.
  async function start(file: File, confirm: string[], onStarted: (answer: Started[P]) => void) {
    setError(null);
    if (file.size > MAX_UPLOAD_BYTES) {
      setError(new ApiError(413, undefined, undefined));
      return;
    }
    setProgress(0);
    const query = confirm.map((c) => `${c}=true`).join("&");
    const u = uploadZip<Started[P]>(query ? `${path}?${query}` : path, file, setProgress);
    upload.current = u;
    try {
      const answer = await u.done;
      if (mounted.current) onStarted(answer);
    } catch (e) {
      endSessionOn401(client, e);
      if (mounted.current && !(e instanceof DOMException && e.name === "AbortError")) setError(e);
    } finally {
      upload.current = null;
      if (mounted.current) setProgress(null);
    }
  }

  return {
    progress,
    error,
    start,
    cancel: () => upload.current?.abort(),
    clearError: () => {
      setError(null);
    },
  };
}
