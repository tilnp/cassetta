import { useSyncExternalStore } from "react";

// A guest's keyboard shortcuts, on or off (ADR-0036): in this browser only. Its other tabs hear of a change from the browser (its storage event). A browser may
// refuse storage; then a choice lasts until the page is left. The admin's are never kept here.
export const KEY = "cassetta.shortcuts"; // "on" or "off"; anything else counts as not chosen

export interface Here {
  on: boolean;
  kept: boolean; // false: the browser refuses to keep it
}

function read(): Here {
  try {
    return { on: localStorage.getItem(KEY) !== "off", kept: true };
  } catch {
    return { on: true, kept: true };
  }
}

let here: Here | undefined;
const listeners = new Set<() => void>();
const now = () => (here ??= read());

function change(next: Here) {
  here = next;
  for (const tell of listeners) tell();
}

export function readAgain() {
  change(read());
}

export function switchHere(on: boolean) {
  let kept = true;
  try {
    localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    kept = false;
  }
  change({ on, kept });
}

const stored = (e: StorageEvent) => {
  if (e.key === null || e.key === KEY) readAgain();
};
const back = (e: PageTransitionEvent) => {
  if (e.persisted && now().kept) readAgain();
};

function subscribe(tell: () => void) {
  if (listeners.size === 0) {
    addEventListener("storage", stored);
    addEventListener("pageshow", back);
  }
  listeners.add(tell);
  return () => {
    listeners.delete(tell);
    if (listeners.size > 0) return;
    removeEventListener("storage", stored);
    removeEventListener("pageshow", back);
  };
}

export const useShortcutsHere = () => useSyncExternalStore(subscribe, now);
