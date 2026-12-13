// The viewer's display preference (docs/design.md, Settings → Appearance): follow the system, or always light or
// dark. It lives in this browser only (a guest has no account to keep it in) and is applied to the root element as
// data-scheme, which picks the scheme of every light-dark() token (src/styles/index.css).

export type Scheme = "system" | "light" | "dark";

export const SCHEME_KEY = "cassetta.scheme";

const schemes: readonly Scheme[] = ["system", "light", "dark"];

function isScheme(v: string | null): v is Scheme {
  return v !== null && (schemes as readonly string[]).includes(v);
}

// readScheme is the stored choice; nothing stored, an unknown value or a browser that refuses storage is System.
export function readScheme(): Scheme {
  try {
    const v = localStorage.getItem(SCHEME_KEY);
    return isScheme(v) ? v : "system";
  } catch {
    return "system";
  }
}

// storeScheme keeps the choice; System forgets it. A browser that refuses storage keeps it for this page only.
export function storeScheme(scheme: Scheme): void {
  try {
    if (scheme === "system") localStorage.removeItem(SCHEME_KEY);
    else localStorage.setItem(SCHEME_KEY, scheme);
  } catch {
    // Private modes may refuse storage: the choice still applies until the page is left.
  }
}

export function applyScheme(scheme: Scheme): void {
  const root = document.documentElement;
  if (scheme === "system") root.removeAttribute("data-scheme");
  else root.setAttribute("data-scheme", scheme);
}
