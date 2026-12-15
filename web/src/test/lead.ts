import { expect } from "vitest";

// expectFullWidthArt: the lead's art is a square as wide as its column (docs/design.md, Lead entry, owner 2026-12-15):
// no sizing by the height the rows leave (a size container) and no cap on its width.
export function expectFullWidthArt(art: Element | null | undefined) {
  expect(art).toHaveClass("aspect-square", "w-full");
  for (const el of [art, art?.closest("li")]) {
    expect(el?.className ?? "").not.toMatch(/container-type|max-w-|size-\[|min-h-0|flex-1/);
  }
}
