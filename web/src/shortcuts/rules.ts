import type { Shortcut } from "./registry";

// matches says whether a key press is the shortcut's key. A character is the one typed, wherever the keyboard has it, and Caps Lock makes no difference;
// Shift with a letter is another key. How Shift helps to type any other character is the layout's business.
export function matches(s: Shortcut, e: KeyboardEvent): boolean {
  if (/^[a-z]$/.test(s.key)) return !e.shiftKey && e.key.toLowerCase() === s.key;
  if (s.key.length === 1) return e.key === s.key;
  return e.key === s.key && e.shiftKey === (s.shift ?? false);
}

// Fields a key types into, or that go to an entry by its first letter.
const TYPED =
  "input:not([type=checkbox], [type=radio], [type=range], [type=button], [type=submit], [type=reset], [type=file]), textarea, select, [contenteditable]:not([contenteditable=false])";

// What has a use of its own for the arrow keys while it has the focus.
const ARROWS = "input:not([type=checkbox]), [role=grid], [role=listbox], [role=menu]";

// The period picker is no <dialog>, but it has keys of its own too.
const DIALOG = "dialog[open], [role=dialog]";

// What a letter typed by mistake would lose: an upload, which leaving the page cancels (components/upload.tsx), and what is typed into the setup
// (features/setup/SetupRoute.tsx).
const KEEP = "[data-no-shortcuts]";

// mayFire says whether a key press is free for a shortcut (ADR-0036).
export function mayFire(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return false;
  if (document.querySelector(`${DIALOG}, ${KEEP}`)) return false;
  const at = e.target instanceof Element ? e.target : document.body;
  if (at.closest(TYPED)) return false;
  if (!e.key.startsWith("Arrow")) return true;
  if (at.closest(ARROWS)) return false;
  return !e.shiftKey || (getSelection()?.isCollapsed ?? true); // else it extends the selection
}
