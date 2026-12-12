import { ApiError, NetworkError } from "./errors";

// genericFailure is the message for a failure a form has no specific text for: offline, or the request id that finds
// the server's log line (ADR-0025).
export function genericFailure(error: unknown): string {
  if (error instanceof NetworkError)
    return "Can't reach Cassetta. Check your connection and try again.";
  const id = error instanceof ApiError ? error.problem?.requestId : undefined;
  return id ? `Something went wrong (request id ${id}).` : "Something went wrong. Try again.";
}
