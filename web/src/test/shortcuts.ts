import { act, fireEvent } from "@testing-library/react";

import { SHORTCUTS, type Shortcut, type ShortcutId } from "../shortcuts/registry";

// press presses a shortcut's key as the registry has it (ADR-0036), at the element that has the focus or at another. It says whether the browser may still do
// something with the key.
export function press(
  id: ShortcutId,
  init: KeyboardEventInit = {},
  on: Element = document.activeElement ?? document.body,
): boolean {
  const s = SHORTCUTS.find((s) => s.id === id) as Shortcut;
  return fireEvent.keyDown(on, { key: s.key, shiftKey: s.shift ?? false, ...init });
}

const state = () => document.querySelector("[data-shortcuts]")?.getAttribute("data-shortcuts");

// shortcutsAre waits until the page knows whether they are on.
export async function shortcutsAre(want: "on" | "off") {
  await vi.waitFor(() => {
    expect(state()).toBe(want);
  });
  await act(() => Promise.resolve());
}

// said is what the last shortcut chose, as it is read out.
export const said = () => document.querySelector("[data-shortcuts]")?.textContent;
