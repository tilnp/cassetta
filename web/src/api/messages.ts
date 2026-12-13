import { ApiError, NetworkError } from "./errors";

// genericFailure is the message for a failure a form has no specific text for: offline, or, for the admin only
// (useIsAdmin), the request id that finds the server's log line (ADR-0025, ADR-0012 amendment 2026-12-13).
export function genericFailure(error: unknown, admin: boolean): string {
  if (error instanceof NetworkError)
    return "Can't reach Cassetta. Check your connection and try again.";
  const id = admin && error instanceof ApiError ? error.problem?.requestId : undefined;
  return id ? `Something went wrong (request id ${id}).` : "Something went wrong. Try again.";
}
