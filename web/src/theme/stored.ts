import { AUTOMATIC, builtIn, DEFAULT_DARK, DEFAULT_LIGHT } from "./builtin";
import type { Colors } from "./colors";
import { MAX_OWN, readColors, readOwnTheme, type OwnTheme } from "./own";

// What this browser keeps of the themes (ADR-0035): a guest's choice and own themes, and a copy of the look the admin has in use. Anything may have
// been written there, so all of it is checked. A browser may refuse storage altogether; then a choice lasts until the page is left.
export const CHOICE_KEY = "cassetta.theme"; // AUTOMATIC, a built-in theme's id or an own one's
export const OWN_KEY = "cassetta.themes"; // OwnTheme[]
export const ADMIN_KEY = "cassetta.admin-theme"; // a Look
export const SCHEME_KEY = "cassetta.scheme"; // the switch of 0.6 and older, "light" or "dark": only read, so that going back finds it

// A Look is what a page is drawn with: AUTOMATIC, a built-in theme's id, or the colors of an own one.
export type Look = string | Colors;

const isListed = (id: unknown): id is string => id === AUTOMATIC || builtIn(id) !== undefined;

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function readJSON(key: string): unknown {
  try {
    return JSON.parse(read(key) ?? "null");
  } catch {
    return null;
  }
}

// write reports whether the browser keeps it.
function write(key: string, value: string | null): boolean {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
    return true;
  } catch {
    return false;
  }
}

export function readOwn(): OwnTheme[] {
  const v = readJSON(OWN_KEY);
  if (!Array.isArray(v)) return [];
  const themes = v.map(readOwnTheme).filter((t) => t !== undefined);
  return themes.filter((t, i) => themes.findIndex((o) => o.id === t.id) === i).slice(0, MAX_OWN);
}

export const storeOwn = (themes: readonly OwnTheme[]) => write(OWN_KEY, JSON.stringify(themes));

// readChoice is the theme chosen in this browser. Before the first choice, that is what the switch of 0.6 said.
export function readChoice(own: readonly OwnTheme[] = readOwn()): string {
  const stored = read(CHOICE_KEY);
  if (stored !== null)
    return isListed(stored) || own.some((t) => t.id === stored) ? stored : AUTOMATIC;
  const scheme = read(SCHEME_KEY);
  return scheme === "light" || scheme === "dark" ? `default-${scheme}` : AUTOMATIC;
}

export const storeChoice = (id: string) => write(CHOICE_KEY, id);

export function readAdminLook(): Look | undefined {
  const v = readJSON(ADMIN_KEY);
  return isListed(v) ? v : readColors(v);
}

export const storeAdminLook = (look: Look | undefined) =>
  write(ADMIN_KEY, look === undefined ? null : JSON.stringify(look));

// lookOf is what the page is drawn with when id is chosen.
export const lookOf = (id: string, own: readonly OwnTheme[]): Look =>
  own.find((t) => t.id === id)?.colors ?? (isListed(id) ? id : AUTOMATIC);

// colorsOf is the six colors that id draws the page with; dark is the system's scheme, which Automatic follows.
export const colorsOf = (id: string, own: readonly OwnTheme[], dark: boolean): Colors =>
  (own.find((t) => t.id === id) ?? builtIn(id) ?? (dark ? DEFAULT_DARK : DEFAULT_LIGHT)).colors;

// storedLook is what a page starts with: the admin's, as long as this browser is theirs, else its own choice.
export function storedLook(): Look {
  const own = readOwn();
  return readAdminLook() ?? lookOf(readChoice(own), own);
}
