import { applyScheme, readScheme, SCHEME_KEY, storeScheme } from "./theme";

// The viewer's display preference (docs/design.md, Settings → Appearance): System, Light or Dark, kept in this
// browser and applied to the root as data-scheme.
describe("the display preference", () => {
  afterEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("data-scheme");
  });

  it("is System when nothing is stored", () => {
    expect(readScheme()).toBe("system");
  });

  it("reads back a stored choice", () => {
    storeScheme("dark");
    expect(readScheme()).toBe("dark");
    storeScheme("light");
    expect(readScheme()).toBe("light");
  });

  it("forgets the stored value when System is chosen", () => {
    storeScheme("dark");
    storeScheme("system");
    expect(localStorage.getItem(SCHEME_KEY)).toBeNull();
    expect(readScheme()).toBe("system");
  });

  it("treats an unknown stored value as System", () => {
    localStorage.setItem(SCHEME_KEY, "sepia");
    expect(readScheme()).toBe("system");
  });

  it("is System when the browser refuses storage", () => {
    const get = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    const set = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    expect(readScheme()).toBe("system");
    expect(() => {
      storeScheme("dark");
    }).not.toThrow();
    get.mockRestore();
    set.mockRestore();
  });

  it("sets data-scheme for Light and Dark and clears it for System", () => {
    const root = document.documentElement;
    applyScheme("dark");
    expect(root).toHaveAttribute("data-scheme", "dark");
    applyScheme("light");
    expect(root).toHaveAttribute("data-scheme", "light");
    applyScheme("system");
    expect(root).not.toHaveAttribute("data-scheme");
  });
});
