// Where the focus was before the click or the key that wants to leave a page: Stay puts it back there (ADR-0005). A click has moved it to its link by the
// time that the question opens, or in Safari away from the field, and so has a shortcut (follow).
let pressed: Element | null | undefined; // before the press that a click ends
let followed: Element | null | undefined; // before a shortcut's own focus and click

function press() {
  pressed = document.activeElement;
}

// A click by a key (Enter on a link) had no press; the last one may have been a drag, which no click ended.
function click(e: MouseEvent) {
  if (e.detail === 0) pressed = undefined;
}

function clicked() {
  pressed = undefined;
}

// watchPresses remembers it for clicks, until the function it returns is called.
export function watchPresses(): () => void {
  window.addEventListener("pointerdown", press, true);
  window.addEventListener("click", click, true);
  window.addEventListener("click", clicked);
  return () => {
    window.removeEventListener("pointerdown", press, true);
    window.removeEventListener("click", click, true);
    window.removeEventListener("click", clicked);
    clicked();
  };
}

// fromHere does what a shortcut does with the focus and remembers where it was, as long as it takes.
export function fromHere(act: () => void) {
  followed = document.activeElement;
  try {
    act();
  } finally {
    followed = undefined;
  }
}

// Where the focus belongs after Stay, and after leaving: there it is as after the click or the key without a question.
let from: { stay: Element | null; leave: Element | null } = { stay: null, leave: null };

// markLeaving is called as somebody wants to leave, before the question can open. The browser's own buttons don't move the focus.
export function markLeaving(byBrowser = false) {
  const leave = document.activeElement;
  const before = followed !== undefined ? followed : pressed;
  from = { stay: byBrowser || before === undefined ? leave : before, leave };
}

export const leavingFrom = () => from;

// focusAgain gives the focus to el, or to nothing if nothing had it.
export function focusAgain(el: Element | null) {
  if (el instanceof HTMLElement && el !== document.body) el.focus({ preventScroll: true });
  else if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
}
