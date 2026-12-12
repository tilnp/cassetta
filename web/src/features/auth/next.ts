// safeNext keeps a ?next= target only if it is a path of this app, so a crafted sign-in link can't send the admin
// to another site after signing in.
export function safeNext(raw: string | null): string {
  if (raw === null || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\"))
    return "/";
  return raw;
}
