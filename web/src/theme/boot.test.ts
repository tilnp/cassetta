import { AUTOMATIC } from "./builtin";
import { applyLook } from "./apply";
import { ADMIN_KEY, CHOICE_KEY } from "./stored";

// The page's first script (ADR-0035): it runs once, when it is loaded.
const run = async () => {
  vi.resetModules();
  await import("./boot");
};

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
  applyLook(AUTOMATIC);
});

const root = document.documentElement;

describe("the script before the first paint", () => {
  it("draws the page with the stored theme", async () => {
    localStorage.setItem(CHOICE_KEY, "moss");
    await run();
    expect(root).toHaveAttribute("data-scheme", "dark");
    expect(root.style.getPropertyValue("--color-bg")).toBe("#0e140c");
  });

  it("takes the admin's look first", async () => {
    localStorage.setItem(CHOICE_KEY, "moss");
    localStorage.setItem(ADMIN_KEY, '"sand"');
    await run();
    expect(root.style.getPropertyValue("--color-bg")).toBe("#fbf8e6");
  });

  it("leaves the page to the system when nothing is stored", async () => {
    await run();
    expect(root).not.toHaveAttribute("data-scheme");
    expect(root.style).toHaveLength(0);
  });

  it("never throws", async () => {
    localStorage.setItem(CHOICE_KEY, "moss");
    vi.spyOn(root, "setAttribute").mockImplementation(() => {
      throw new Error("broken");
    });
    await expect(run()).resolves.toBeUndefined();
  });
});
