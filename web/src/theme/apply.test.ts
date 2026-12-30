import { applyLook } from "./apply";
import { AUTOMATIC, builtIn } from "./builtin";
import { calculate, TOKENS, type Colors } from "./colors";

const root = document.documentElement;
const token = (name: string) => root.style.getPropertyValue(`--color-${name}`);
const own: Colors = {
  background: "#fafafa",
  surface: "#ffffff",
  border: "#dddddd",
  text: "#111111",
  mutedText: "#555555",
  accent: "#0050a0",
};

afterEach(() => {
  applyLook(AUTOMATIC);
});

describe("a look on the page", () => {
  it.each([
    ["default-light", "light"],
    ["default-dark", "dark"],
  ])("%s is the stylesheet's own tokens in one scheme", (id, scheme) => {
    applyLook(id);
    expect(root).toHaveAttribute("data-scheme", scheme);
    expect(root.style).toHaveLength(0);
  });

  it("a built-in theme sets every token, and its scheme by its background", () => {
    applyLook("midnight");
    expect(root).toHaveAttribute("data-scheme", "dark");
    expect(token("bg")).toBe("#0a0f1a");
    for (const name of TOKENS) expect(token(name), name).toMatch(/^#[0-9a-f]{6}$/);
    applyLook("sand");
    expect(root).toHaveAttribute("data-scheme", "light");
    expect(token("bg")).toBe("#fbf8e6");
  });

  it("a high contrast theme's status texts get its contrast", () => {
    applyLook("high-contrast-light");
    const theme = builtIn("high-contrast-light");
    expect(theme && token("danger")).toBe(theme && calculate(theme.colors, 7).danger);
  });

  it("an own theme does the same", () => {
    applyLook(own);
    expect(root).toHaveAttribute("data-scheme", "light");
    expect(token("fg")).toBe("#111111");
    expect(root.style).toHaveLength(TOKENS.length);
  });

  it.each([AUTOMATIC, "gone"])("%s leaves nothing of the one before: the system decides", (id) => {
    applyLook(own);
    applyLook(id);
    expect(root).not.toHaveAttribute("data-scheme");
    expect(root.style).toHaveLength(0);
  });
});
