// safeNext keeps a ?next= target only if it is a path of this app, so a crafted sign-in link can't send the admin
// to another site after signing in. The target is parsed as the browser would parse it (which drops tabs and
// newlines, so "/\t/evil.example" is "//evil.example"), and only a same-origin result is kept.
export function safeNext(raw: string | null): string {
  if (raw === null || !raw.startsWith("/")) return "/";
  let url: URL;
  try {
    url = new URL(raw, window.location.origin);
  } catch {
    return "/";
  }
  if (url.origin !== window.location.origin) return "/";
  return url.pathname + url.search + url.hash;
}
