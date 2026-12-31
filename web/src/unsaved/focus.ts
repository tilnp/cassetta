// Where the focus was before the click or the key that wants to leave a page: Stay puts it back there (ADR-0005). A click has moved it to its link by the
// time that the question opens, or in Safari away from the field, and so has a shortcut (follow).
let pressed: Element | null | undefined; // before the last press
let clicked: Element | null | undefined; // before the press that the click ends which is handled now
let followed: Element | null | undefined; // before a shortcut's own focus and click
let waiting: Element | null = null; // what gets the focus once a save has ended

function press() {
  pressed = document.activeElement;
}

// Many presses end in no click: the right button's, a drag's, a scroll by touch. And a click by a key (Enter on a link) had no press.
function click(e: MouseEvent) {
  clicked = e.detail === 0 ? undefined : pressed;
}

function afterClick() {
  clicked = undefined;
}

// watchPresses remembers it for clicks, until the function it returns is called.
export function watchPresses(): () => void {
  window.addEventListener("pointerdown", press, true);
  window.addEventListener("click", click, true);
  window.addEventListener("click", afterClick);
  return () => {
    window.removeEventListener("pointerdown", press, true);
    window.removeEventListener("click", click, true);
    window.removeEventListener("click", afterClick);
    afterClick();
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

// focusLater names what gets the focus back once a save has ended: a form that lets nothing be changed meanwhile can't keep it.
export function focusLater(el: Element | null) {
  waiting = el;
}

// Where the focus belongs after Stay, and after leaving: there it is as after the click or the key without a question.
let from: { stay: Element | null; leave: Element | null } = { stay: null, leave: null };

// markLeaving is called as somebody wants to leave, before the question can open. The browser's own buttons don't move the focus.
export function markLeaving(byBrowser = false) {
  const leave = document.activeElement;
  const before = followed !== undefined ? followed : clicked;
  const stay = byBrowser || before === undefined ? leave : before;
  from = { stay: stay === document.body ? (waiting ?? stay) : stay, leave };
}

export const leavingFrom = () => from;

// focusAgain gives the focus to el, or to nothing if nothing had it.
export function focusAgain(el: Element | null) {
  if (el instanceof HTMLElement && el !== document.body) el.focus({ preventScroll: true });
  else if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
}
