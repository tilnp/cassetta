import { useSyncExternalStore } from "react";

import { applyLook } from "./apply";
import { AUTOMATIC } from "./builtin";
import { MAX_OWN, type OwnTheme } from "./own";
import {
  ADMIN_KEY,
  CHOICE_KEY,
  lookOf,
  OWN_KEY,
  readAdminLook,
  readChoice,
  readOwn,
  storeAdminLook,
  storeChoice,
  storeOwn,
  type Look,
} from "./stored";

// The themes of this browser while a page is open (ADR-0035): what it keeps, what the page is drawn with, and who hears of a change. The other tabs hear of it
// from the browser (its storage event), so all of them follow at once.
export interface Here {
  choice: string; // the theme chosen in this browser: a guest's, or the admin's until they choose one for the first time
  own: readonly OwnTheme[]; // a guest's own themes
  admin: Look | undefined; // the look of the admin, whose browser this is
  kept: boolean; // false: the browser refuses to keep anything, so all this lasts until the page is left
}

const read = (): Here => {
  const own = readOwn();
  return { choice: readChoice(own), own, admin: readAdminLook(), kept: true };
};

let here: Here | undefined;
const listeners = new Set<() => void>();

export const themesHere = () => (here ??= read());

function change(next: Here) {
  here = next;
  applyLook(next.admin ?? lookOf(next.choice, next.own));
  for (const tell of listeners) tell();
}

// readAgain draws the page with what the browser has stored now.
export function readAgain() {
  change(read());
}

// latest is what a change starts from: another tab may have stored something since. Not when the browser keeps nothing: then only this page knows.
const latest = () => (themesHere().kept ? read() : themesHere());

export function chooseHere(id: string) {
  change({ ...latest(), choice: id, kept: storeChoice(id) });
}

// saveHere adds a theme, or replaces the one with its id, and chooses it. It says no when there are as many as there can be.
export function saveHere(theme: OwnTheme): boolean {
  const now = latest();
  const known = now.own.some((t) => t.id === theme.id);
  if (!known && now.own.length >= MAX_OWN) return false;
  const own = known ? now.own.map((t) => (t.id === theme.id ? theme : t)) : [...now.own, theme];
  change({ ...now, own, choice: theme.id, kept: storeOwn(own) && storeChoice(theme.id) });
  return true;
}

// deleteHere removes a theme; when it was the chosen one, Automatic is from then on.
export function deleteHere(id: string) {
  const now = latest();
  const own = now.own.filter((t) => t.id !== id);
  const choice = now.choice === id ? AUTOMATIC : now.choice;
  change({ ...now, own, choice, kept: storeOwn(own) && storeChoice(choice) });
}

// setAdminLook draws the page with the admin's look, or with this browser's own choice again, and keeps a copy for the next page's first paint.
export function setAdminLook(admin: Look | undefined) {
  const now = latest();
  if (JSON.stringify(now.admin) === JSON.stringify(admin) && here) return;
  change({ ...now, admin, kept: storeAdminLook(admin) });
}

// followThemes draws the page anew when another tab changed something, and when it comes back from the browser's memory (Back), where it heard of nothing.
export function followThemes(): () => void {
  const stored = (e: StorageEvent) => {
    if (e.key === null || [CHOICE_KEY, OWN_KEY, ADMIN_KEY].includes(e.key)) readAgain();
  };
  const back = (e: PageTransitionEvent) => {
    if (e.persisted && themesHere().kept) readAgain();
  };
  addEventListener("storage", stored);
  addEventListener("pageshow", back);
  return () => {
    removeEventListener("storage", stored);
    removeEventListener("pageshow", back);
  };
}

const subscribe = (tell: () => void) => {
  listeners.add(tell);
  return () => listeners.delete(tell);
};

export const useThemesHere = () => useSyncExternalStore(subscribe, themesHere);
