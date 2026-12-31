import type { Schemas } from "../api/client";
import { fixedKinds, overviewKinds } from "../timeframes";

// Every keyboard shortcut of the page (ADR-0036). The one key listener (Shortcuts.tsx) and the list of them (ShortcutsDialog.tsx) both read this, and a page can
// only give an action to an id that is here (useShortcut).
export type Place = "every" | "overview" | "rewind" | "settings";

export interface Shortcut {
  id: string;
  place: Place;
  key: string; // the character typed, a letter in lower case, or the key's name
  shift?: boolean; // for a named key only: a character says what was typed
  text: string;
  // has: who has it; every viewer, also while the viewer isn't known, without it. As the pages decide it, which give an action only to what they show.
  has?: (viewer: Schemas["Viewer"] | undefined) => boolean;
}

// The places in the list's order.
export const PLACES: readonly { place: Place; title: string }[] = [
  { place: "every", title: "On every page" },
  { place: "overview", title: "Overview" },
  { place: "rewind", title: "Rewind" },
  { place: "settings", title: "Settings" },
];

const timeframes: Shortcut["has"] = (viewer) => {
  const fixed = viewer ? fixedKinds(viewer).length : 0;
  return fixed > 1 || (fixed === 1 && viewer !== undefined && overviewKinds(viewer).length > 1);
};
const rewind: Shortcut["has"] = (viewer) => (viewer?.rewind.length ?? 0) > 0;
const periods: Shortcut["has"] = (viewer) =>
  viewer?.rewind.some((r) => r.kind !== "all-time") ?? false; // all time has none before or after it
const kinds: Shortcut["has"] = (viewer) => (viewer?.rewind.length ?? 0) > 1;

export const SHORTCUTS = [
  { id: "page.overview", place: "every", key: "o", text: "Open the overview" },
  { id: "page.rewind", place: "every", key: "r", text: "Open Rewind", has: rewind },
  { id: "page.settings", place: "every", key: "s", text: "Open Settings" },
  { id: "page.about", place: "every", key: "a", text: "Open About" },
  { id: "list", place: "every", key: "?", text: "Show this list" },
  {
    id: "overview.previous",
    place: "overview",
    key: "ArrowLeft",
    text: "Previous time frame",
    has: timeframes,
  },
  {
    id: "overview.next",
    place: "overview",
    key: "ArrowRight",
    text: "Next time frame",
    has: timeframes,
  },
  {
    id: "rewind.previous",
    place: "rewind",
    key: "ArrowLeft",
    text: "Previous period",
    has: periods,
  },
  { id: "rewind.next", place: "rewind", key: "ArrowRight", text: "Next period", has: periods },
  {
    id: "rewind.shorter",
    place: "rewind",
    key: "ArrowLeft",
    shift: true,
    text: "Shorter period, such as a month of a year",
    has: kinds,
  },
  {
    id: "rewind.longer",
    place: "rewind",
    key: "ArrowRight",
    shift: true,
    text: "Longer period, such as the month of a week",
    has: kinds,
  },
  {
    id: "settings.previous",
    place: "settings",
    key: "ArrowUp",
    shift: true,
    text: "Previous section",
  },
  { id: "settings.next", place: "settings", key: "ArrowDown", shift: true, text: "Next section" },
] as const satisfies readonly Shortcut[];

export type ShortcutId = (typeof SHORTCUTS)[number]["id"];

// shortcutsOf are the ones a viewer has.
export const shortcutsOf = (viewer: Schemas["Viewer"] | undefined) =>
  SHORTCUTS.filter((s: Shortcut) => s.has?.(viewer) ?? true);

// What the browser and the page's parts do by themselves, with the shortcuts on or off. No listener is behind them: one that confirmed on Enter could start
// a restore or delete something.
export const ALWAYS: readonly { key: string; text: string }[] = [
  { key: "Escape", text: "Close what is open" },
  { key: "Enter", text: "Press the focused button, or send the form you are in" },
];
