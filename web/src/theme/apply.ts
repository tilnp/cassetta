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

// applyLook draws the page with a look: its scheme (data-scheme, src/styles/index.css) and its color tokens, set as custom properties, which
// the Content-Security-Policy allows. Nothing is asked of the server and nothing is computed again.
export function applyLook(look: Look, root: HTMLElement = document.documentElement): void {
  const [tokens, colors] = tokensOf(look);
  if (colors) root.setAttribute("data-scheme", isDark(colors.background) ? "dark" : "light");
  else root.removeAttribute("data-scheme"); // Automatic: the system's
  for (const token of TOKENS) {
    if (tokens) root.style.setProperty(`--color-${token}`, tokens[token]);
    else root.style.removeProperty(`--color-${token}`);
  }
}
