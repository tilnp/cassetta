import { act, renderHook } from "@testing-library/react";

import { KEY, readAgain, switchHere, useShortcutsHere } from "./here";

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
  readAgain();
});

describe("a guest's keyboard shortcuts, kept in this browser", () => {
  it("are on until they are switched off, and on again", () => {
    const { result } = renderHook(() => useShortcutsHere());
    expect(result.current).toEqual({ on: true, kept: true });
    act(() => {
      switchHere(false);
    });
    expect(result.current).toEqual({ on: false, kept: true });
    expect(localStorage.getItem(KEY)).toBe("off");
    act(() => {
      switchHere(true);
    });
    expect(result.current).toEqual({ on: true, kept: true });
    expect(localStorage.getItem(KEY)).toBe("on");
  });

  it.each([
    ["off", false],
    ["on", true],
    ["", true],
    ["OFF?", true],
    ['{"on":false}', true],
  ])("with %j stored: on is %s", (stored, on) => {
    localStorage.setItem(KEY, stored);
    readAgain();
    expect(renderHook(() => useShortcutsHere()).result.current.on).toBe(on);
  });

  it("follow another tab, also one that clears everything, and no other key", () => {
    const { result } = renderHook(() => useShortcutsHere());
    const tell = (key: string | null) => {
      act(() => {
        dispatchEvent(new StorageEvent("storage", { key }));
      });
    };
    localStorage.setItem(KEY, "off");
    tell("cassetta.theme");
    expect(result.current.on).toBe(true);
    tell(KEY);
    expect(result.current.on).toBe(false);
    localStorage.clear();
    tell(null);
    expect(result.current.on).toBe(true);
  });

  it("are read again when the page comes back from the browser's memory", () => {
    const { result } = renderHook(() => useShortcutsHere());
    localStorage.setItem(KEY, "off");
    act(() => {
      dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
    });
    expect(result.current.on).toBe(false);
  });

  it("last until the page is left where the browser keeps nothing", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("no", "SecurityError");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("no", "SecurityError");
    });
    readAgain();
    const { result } = renderHook(() => useShortcutsHere());
    expect(result.current.on).toBe(true);
    act(() => {
      switchHere(false);
    });
    expect(result.current).toEqual({ on: false, kept: false });
    act(() => {
      dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
    });
    expect(result.current.on).toBe(false);
  });
});
