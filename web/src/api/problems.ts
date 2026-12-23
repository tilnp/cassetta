import { ApiError } from "./errors";

// fieldErrors lists a 400's failing fields (JSON pointers or parameter names) with their rules (ADR-0025: never
// the submitted values). Empty for any other error.
export function fieldErrors(error: unknown): Map<string, string> {
  const out = new Map<string, string>();
  if (!(error instanceof ApiError) || error.status !== 400) return out;
  const errors = (error.problem as { errors?: unknown } | undefined)?.errors;
  if (!Array.isArray(errors)) return out;
  for (const e of errors as unknown[]) {
    if (typeof e !== "object" || e === null) continue;
    const { path, rule } = e as { path?: unknown; rule?: unknown };
    if (typeof path === "string" && typeof rule === "string" && !out.has(path)) out.set(path, rule);
  }
  return out;
}

const PROBLEM_TYPES = "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#";

// problemType is the name of the problem's own type (docs/api/problems.md, ADR-0025); undefined for a generic problem
// or no answer.
export function problemType(error: unknown): string | undefined {
  const type = error instanceof ApiError ? error.problem?.type : undefined;
  return type?.startsWith(PROBLEM_TYPES) ? type.slice(PROBLEM_TYPES.length) : undefined;
}
