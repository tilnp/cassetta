import { act, render, screen } from "@testing-library/react";

import { FormDialog, ModalBody, showModal } from "./Dialog";

// jsdom lays nothing out and has no ResizeObserver: the heights are set here, and a size change is told by hand. What a browser
// makes of it (the keys, the focus) is in e2e/tests/modal-scroll.spec.ts.
let resized: () => void = () => undefined;
const observed: Element[] = [];
class Observer {
  constructor(callback: () => void) {
    resized = callback;
  }
  observe(el: Element) {
    observed.push(el);
  }
  disconnect() {
    observed.length = 0;
  }
}

let height = 0;
const setHeight = (px: number) => {
  height = px;
  act(() => {
    resized();
  });
};

beforeEach(() => {
  height = 0;
  observed.length = 0;
  vi.stubGlobal("ResizeObserver", Observer);
  vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(100);
  vi.spyOn(Element.prototype, "scrollHeight", "get").mockImplementation(() => height);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function show() {
  const { container, unmount } = render(<ModalBody title="Single days">Plays per day.</ModalBody>);
  const body = container.querySelector("[data-modal-body]");
  if (!(body instanceof HTMLElement)) throw new Error("no body");
  return { body, unmount };
}

describe("ModalBody", () => {
  it("is a named Tab stop only while its content is taller than it", () => {
    const { body } = show();
    for (const [px, scrolls] of [
      [100, false],
      [101, true],
      [400, true],
      [80, false],
    ] as const) {
      setHeight(px);
      expect(body, String(px)).toHaveAttribute("tabindex", scrolls ? "0" : "-1");
      const named = screen.queryByRole("group", { name: "Content of Single days" });
      if (scrolls) expect(named).toBe(body);
      else expect(named).toBeNull();
    }
  });

  it("keeps the focus when its content no longer needs scrolling", () => {
    const { body } = show();
    setHeight(400);
    body.focus();
    setHeight(80);
    expect(body).toHaveFocus();
  });

  it("watches its own size and its content's, until it goes", () => {
    const { body, unmount } = show();
    expect(observed).toEqual([body, body.firstElementChild]);
    unmount();
    expect(observed).toEqual([]);
  });

  it("shows its content where there is no ResizeObserver", () => {
    vi.stubGlobal("ResizeObserver", undefined);
    height = 400;
    const { body } = show();
    expect(body).toHaveTextContent("Plays per day.");
    expect(body).toHaveAttribute("tabindex", "0");
  });
});

describe("showModal", () => {
  // At a zoom of 110 % a scrollbar of 15 px is 15.45 px wide; offsetWidth and clientWidth are whole.
  it("keeps the scrollbar's exact width free, and nothing after closing", () => {
    height = 400;
    vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(50);
    vi.spyOn(Element.prototype, "clientWidth", "get").mockReturnValue(35);
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (
      this: Element,
    ) {
      return new DOMRect(0, 0, this.childElementCount > 0 ? 50 : 34.55, 1);
    });
    const dialog = document.createElement("dialog");
    document.body.append(dialog);
    const close = showModal(dialog);
    const kept = () => document.documentElement.style.getPropertyValue("--page-scrollbar");
    expect(parseFloat(kept())).toBeCloseTo(15.45, 5);
    close();
    expect(kept()).toBe("");
    dialog.remove();
  });

  // The question about unsaved changes lies over the theme editor.
  it.each([
    ["upper", [1, 0]],
    ["lower", [0, 1]],
  ])("keeps the space until both of two dialogs are closed, the %s one first", (_, order) => {
    height = 400;
    const dialogs = [0, 1].map(() => document.body.appendChild(document.createElement("dialog")));
    const closes = dialogs.map((dialog) => showModal(dialog));
    const kept = () => document.documentElement.style.getPropertyValue("--page-scrollbar");
    expect(kept()).not.toBe("");
    closes[order[0] ?? 0]?.();
    expect(kept()).not.toBe("");
    closes[order[1] ?? 0]?.();
    expect(kept()).toBe("");
    for (const dialog of dialogs) dialog.remove();
  });
});

// Chrome closes a dialog on Esc whatever the page says, if nothing was clicked or typed since the last Esc: a cancel that can't be prevented, then close.
describe("a dialog that the browser closes by itself", () => {
  const show = (onClose: () => void) => {
    const { unmount } = render(
      <FormDialog title="Editor" onClose={onClose} keep returnFocus={() => undefined}>
        <input aria-label="Name" />
      </FormDialog>,
    );
    const dialog = screen.getByRole<HTMLDialogElement>("dialog");
    return { dialog, unmount };
  };

  it("is shown again before it hears of it, with the focus where it was", () => {
    const heard: boolean[] = [];
    const { dialog } = show(() => heard.push(dialog.open));
    screen.getByRole("textbox").focus();
    dialog.dispatchEvent(new Event("cancel"));
    expect(heard).toEqual([]);
    screen.getByRole("button", { name: "Close" }).focus(); // it gives it to the first button as it shows it again
    dialog.close(); // as the browser does next
    expect(heard).toEqual([true]);
    expect(dialog.open).toBe(true);
    expect(screen.getByRole("textbox")).toHaveFocus();
  });

  it("isn't shown again when the page closes it", () => {
    const closed = vi.fn();
    const { dialog, unmount } = show(closed);
    unmount();
    expect(dialog.open).toBe(false);
    expect(closed).not.toHaveBeenCalled();
  });
});
