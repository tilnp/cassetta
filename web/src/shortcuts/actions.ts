import { useEffect, useRef, type RefObject } from "react";

import { fromHere } from "../unsaved/focus";
import type { ShortcutId } from "./registry";

// What each shortcut does on the page as it is now (ADR-0036). A part of the page gives its shortcuts their actions for as long as it shows what they do, so a
// shortcut works exactly where the page has it. An action returns what the change is called, for the line that is only read out, if the page doesn't say it.
export type Action = () => string | undefined;

// null: there is nothing further in that direction. The key is the shortcut's all the same, so the browser doesn't do something else with it at an end.
const actions = new Map<ShortcutId, RefObject<Action | null>>();

export const actionOf = (id: ShortcutId): Action | null | undefined => actions.get(id)?.current;

// useShortcut gives a shortcut its action; undefined: the page doesn't have it now, such as while it loads.
export function useShortcut(id: ShortcutId, action: Action | null | undefined) {
  const latest = useRef<Action | null>(null);
  const here = action !== undefined;
  useEffect(() => {
    latest.current = action ?? null;
  });
  useEffect(() => {
    if (!here) return;
    actions.set(id, latest);
    return () => {
      if (actions.get(id) === latest) actions.delete(id);
    };
  }, [id, here]);
}

// follow does what a click on a link does, the focus included. Safari doesn't focus a clicked link; a key must, or the focus would stay on a page that is gone.
export function follow(link: HTMLAnchorElement | null | undefined) {
  fromHere(() => {
    link?.focus({ preventScroll: true });
    link?.click();
  });
}

// openList opens the list of the shortcuts as its key does, but also while they are off. The button that was pressed gets the focus first, which Safari doesn't
// do, so that it comes back to it.
export function openList(button: HTMLElement) {
  button.focus({ preventScroll: true });
  actionOf("list")?.();
}
