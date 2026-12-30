import { calculate, type ColorName, type Colors } from "./colors";
import { contrast } from "./contrast";

// How a theme of one's own reads (ADR-0035). Under WARN a text is hard to read, which is said and allowed; under REFUSE on the background or a
// surface it is unreadable, and the theme isn't saved. The server refuses it too (internal/domain/theme).
export const WARN = 4.5;
export const REFUSE = 3;

export const TEXTS = ["text", "mutedText", "accent"] as const;

export interface Weak {
  color: (typeof TEXTS)[number];
  on: "background" | "surface" | "hover" | "selected"; // what the text is on
  ratio: number;
  refused: boolean;
}

// weakPairs are the texts of a theme that read badly, in the order of the editor's fields.
export function weakPairs(colors: Colors): Weak[] {
  const tokens = calculate(colors);
  const under: [Weak["on"], string][] = [
    ["background", colors.background],
    ["surface", colors.surface],
    ["hover", tokens["surface-2"]],
    ["selected", tokens["accent-soft"]],
  ];
  return TEXTS.flatMap((color) =>
    under
      .filter(([on]) => on !== "selected" || color !== "mutedText") // nothing muted is on it
      .map(([on, hex]) => ({ color, on, ratio: contrast(colors[color], hex) }))
      .filter(({ ratio }) => ratio < WARN)
      .map((w) => ({
        ...w,
        refused: w.ratio < REFUSE && (w.on === "background" || w.on === "surface"),
      })),
  );
}

// refusedColors are the texts that nobody can read on the background or the surface. It calculates no other color: the boot script asks this of every theme that the
// browser keeps, before the first paint.
export const refusedColors = ({ background, surface, ...colors }: Colors): ColorName[] =>
  TEXTS.filter((c) => [background, surface].some((on) => contrast(colors[c], on) < REFUSE));
