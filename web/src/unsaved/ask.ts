import { useSyncExternalStore } from "react";

import { markLeaving } from "./focus";
import { isUnsaved, unsavedNow } from "./state";

// What somebody wants to do that would lose the changes but is no navigation: the guard asks about it as well (UnsavedGuard).
let asked: (() => void) | undefined;
const listeners = new Set<() => void>();

function tell(next: typeof asked) {
  asked = next;
  for (const heard of listeners) heard();
}

function onAsked(heard: () => void) {
  listeners.add(heard);
  return () => {
    listeners.delete(heard);
  };
}

// askFirst does act: at once if nothing is unsaved, else once the question is answered with it.
export function askFirst(act: () => void) {
  if (!isUnsaved(unsavedNow())) {
    act();
    return;
  }
  markLeaving();
  tell(act);
}

export const useAsked = () => useSyncExternalStore(onAsked, () => asked);

export function forgetAsked() {
  if (asked) tell(undefined);
}
