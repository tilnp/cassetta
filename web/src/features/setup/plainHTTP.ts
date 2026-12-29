// Where this page was opened, as far as typing a secret goes. "insecure": over plain HTTP, where others on the network can read it, and where
// the browser refuses the session cookie. "localhost": also plain HTTP, but nothing leaves the computer, and most browsers take the
// cookie there. "ok": over HTTPS, or the server is told that it runs without (CASSETTA_SECURE_COOKIES=false).
export type AddressKind = "ok" | "localhost" | "insecure";

export function addressKind(
  { protocol, hostname }: { protocol: string; hostname: string },
  secureCookies: boolean,
): AddressKind {
  if (!secureCookies || protocol !== "http:") return "ok";
  const local =
    hostname === "localhost" ||
    hostname.endsWith(".localhost") ||
    hostname === "[::1]" ||
    /^127(\.\d{1,3}){3}$/.test(hostname);
  return local ? "localhost" : "insecure";
}
