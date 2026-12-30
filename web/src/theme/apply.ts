import { builtIn, DEFAULT_DARK, DEFAULT_LIGHT } from "./builtin";
import { calculate, isDark, TOKENS, type Colors, type Token } from "./colors";
import type { Look } from "./stored";

// tokensOf is every token a look sets; none for the defaults, whose tokens are the stylesheet's.
function tokensOf(look: Look): [Record<Token, string> | undefined, Colors | undefined] {
  if (typeof look !== "string") return [calculate(look), look];
  const theme = builtIn(look);
  if (!theme || theme === DEFAULT_LIGHT || theme === DEFAULT_DARK)
    return [undefined, theme?.colors];
  return [calculate(theme.colors, theme.min), theme.colors];
}

// tint colors the browser's own bars around the page, where it has some, like the page's bar at the top of a phone (the surface).
function tint(colors: Colors | undefined) {
  const surfaces: [string, string?][] = colors
    ? [[colors.surface]]
    : [
        [DEFAULT_LIGHT.colors.surface, "(prefers-color-scheme: light)"],
        [DEFAULT_DARK.colors.surface, "(prefers-color-scheme: dark)"],
      ];
  for (const old of document.head.querySelectorAll('meta[name="theme-color"]')) old.remove();
  for (const [surface, media] of surfaces) {
    const meta = document.createElement("meta");
    meta.name = "theme-color";
    meta.content = surface;
    if (media) meta.setAttribute("media", media);
    document.head.append(meta);
  }
}

// applyLook draws the page with a look: its scheme (data-scheme, src/styles/index.css) and its color tokens, set as custom properties, which
// the Content-Security-Policy allows. Nothing is asked of the server and nothing is computed again.
export function applyLook(look: Look): void {
  const root = document.documentElement;
  const [tokens, colors] = tokensOf(look);
  if (colors) root.setAttribute("data-scheme", isDark(colors.background) ? "dark" : "light");
  else root.removeAttribute("data-scheme"); // Automatic: the system's
  for (const token of TOKENS) {
    if (tokens) root.style.setProperty(`--color-${token}`, tokens[token]);
    else root.style.removeProperty(`--color-${token}`);
  }
  tint(colors);
}
