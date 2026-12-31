import { SHORTCUTS, type Shortcut } from "./registry";
import { mayFire, matches } from "./rules";

const of = (id: string) => SHORTCUTS.find((s) => s.id === id) as Shortcut;
const press = (key: string, init: KeyboardEventInit = {}) =>
  new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...init });
const pressOf = (s: Shortcut, init: KeyboardEventInit = {}) =>
  press(s.key, { shiftKey: s.shift ?? false, ...init });
const LETTERS = SHORTCUTS.filter((s) => /^[a-z]$/.test(s.key));
const ARROWS = SHORTCUTS.filter((s) => s.key.startsWith("Arrow"));

describe("which key a shortcut is", () => {
  it.each(SHORTCUTS)("$id is its own key and no other's on its page", (s) => {
    const same = SHORTCUTS.filter((o) => matches(o, pressOf(s))).filter(
      (o) => o.place === s.place || o.place === "every" || s.place === "every",
    );
    expect(same).toEqual([s]);
  });

  it.each(LETTERS)("$id works with Caps Lock, not with Shift", ({ id, key }) => {
    const s = of(id);
    expect(matches(s, press(key.toUpperCase()))).toBe(true);
    expect(matches(s, press(key.toUpperCase(), { shiftKey: true }))).toBe(false);
    expect(matches(s, press(key, { shiftKey: true }))).toBe(false); // both
  });

  it.each(ARROWS)("$id is only itself, with or without Shift", ({ id }) => {
    const s = of(id);
    expect(matches(s, pressOf(s, { shiftKey: !s.shift }))).toBe(false);
  });

  // The question mark is Shift and the key right of 0 in Slovenia, and AZERTY has A where QWERTY has Q.
  it("goes by the character typed, not by the key's place", () => {
    expect(matches(of("list"), press("?", { code: "Minus", shiftKey: true }))).toBe(true);
    expect(matches(of("list"), press("_", { code: "Slash", shiftKey: true }))).toBe(false);
    expect(matches(of("list"), press("?", { code: "KeyM" }))).toBe(true); // without Shift
    expect(matches(of("page.about"), press("a", { code: "KeyQ" }))).toBe(true);
    expect(matches(of("page.about"), press("q", { code: "KeyA" }))).toBe(false);
    expect(matches(of("page.overview"), press("\u043e"))).toBe(false); // Cyrillic, looks the same
  });
});

describe("when a shortcut may fire", () => {
  afterEach(() => {
    getSelection()?.removeAllRanges();
    document.body.replaceChildren();
  });

  // on presses the shortcut's key at the element marked in html and says whether it may fire.
  function on(html: string, s: Shortcut, init: KeyboardEventInit = {}): boolean {
    document.body.innerHTML = html;
    const target = document.querySelector("[data-on]") ?? document.body;
    let may: boolean | undefined;
    const listener = (e: KeyboardEvent) => (may = mayFire(e));
    document.addEventListener("keydown", listener);
    target.dispatchEvent(pressOf(s, init));
    document.removeEventListener("keydown", listener);
    if (may === undefined) throw new Error("no key arrived");
    return may;
  }

  describe.each(SHORTCUTS.map((s) => [s.id, s as Shortcut] as const))("%s", (_, s) => {
    it.each([
      ["the page", ""],
      ["a link", "<a data-on href='/'>x</a>"],
      ["a button", "<button data-on>x</button>"],
      ["a checkbox", "<input type='checkbox' data-on>"],
      ["text that can't be edited", "<p contenteditable='false' data-on>x</p>"],
      ["a closed dialog's page", "<dialog></dialog>"],
    ])("may on %s", (_, html) => {
      expect(on(html, s)).toBe(true);
    });

    it.each([
      ["a text field", "<input data-on>"],
      ["a password field", "<input type='password' data-on>"],
      ["a number field", "<input type='number' data-on>"],
      ["a date field", "<input type='date' data-on>"],
      ["a month field", "<input type='month' data-on>"],
      ["a text area", "<textarea data-on></textarea>"],
      ["a select", "<select data-on></select>"],
      ["editable text", "<div contenteditable data-on></div>"],
      ["something in editable text", "<div contenteditable='true'><b data-on>x</b></div>"],
      ["the page under a dialog", "<dialog open></dialog>"],
      ["a dialog", "<dialog open><button data-on>x</button></dialog>"],
      ["the page beside the period picker", "<div role='dialog'></div>"],
      ["a page that would lose something", "<div data-no-shortcuts></div>"],
    ])("may not on %s", (_, html) => {
      expect(on(html, s)).toBe(false);
    });

    it.each<[string, KeyboardEventInit]>([
      ["Ctrl", { ctrlKey: true }],
      ["Alt", { altKey: true }],
      ["Meta", { metaKey: true }],
      ["text composition", { isComposing: true }],
    ])("may not with %s", (_, init) => {
      expect(on("", s, init)).toBe(false);
    });

    it("may not once something has used the key", () => {
      const used = pressOf(s);
      used.preventDefault();
      expect(mayFire(used)).toBe(false);
    });

    // The controls with a use of their own for the arrow keys.
    it.each([
      ["a radio button", "<input type='radio' data-on>"],
      ["a slider", "<input type='range' data-on>"],
      ["the heatmap", "<div role='grid' data-on></div>"],
      ["a chart", "<div role='listbox' data-on></div>"],
      ["a bar in a chart", "<div role='listbox'><div role='option' data-on></div></div>"],
      ["a menu", "<div role='menu' data-on></div>"],
    ])("on %s only if it is no arrow", (_, html) => {
      expect(on(html, s)).toBe(!s.key.startsWith("Arrow"));
    });

    // Shift with an arrow extends a selection.
    it("with selected text only if it isn't Shift with an arrow", () => {
      document.body.innerHTML = "<p>some text</p>";
      getSelection()?.selectAllChildren(document.querySelector("p") ?? document.body);
      expect(mayFire(pressOf(s))).toBe(!s.shift);
      getSelection()?.collapseToStart(); // a click in a text leaves this
      expect(mayFire(pressOf(s))).toBe(true);
    });
  });
});
