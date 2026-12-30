import { weakPairs, type Weak } from "../../theme/check";
import type { ColorName, Colors } from "../../theme/colors";
import type { FileProblem } from "../../theme/file";
import { MAX_NAME, MAX_OWN } from "../../theme/own";

// What the page calls a theme's colors, and what each is for.
export const COLOR_LABELS: Record<ColorName, { label: string; use: string }> = {
  background: { label: "Background", use: "Behind everything." },
  surface: { label: "Surface", use: "Cards, dialogs and the navigation." },
  border: { label: "Border", use: "Lines around cards. Buttons and fields get a stronger one." },
  text: { label: "Text", use: "Titles, names and numbers." },
  mutedText: { label: "Muted text", use: "Labels, dates and explanations." },
  accent: { label: "Accent", use: "Links, buttons, charts and what is selected." },
};

const ON: Record<Weak["on"], string> = {
  background: "the background",
  surface: "the surface",
  hover: "a row under the pointer",
  selected: "a selected button",
};

export interface Reading {
  color: Weak["color"];
  refused: boolean;
  text: string;
}

const ratioText = (ratio: number) => `${(Math.floor(ratio * 10) / 10).toFixed(1)} : 1`;

// readings says of each text color that reads badly where it is worst: one line per color.
export function readings(colors: Colors): Reading[] {
  const worst = new Map<Weak["color"], Weak>();
  for (const w of weakPairs(colors)) {
    const known = worst.get(w.color);
    const worse = !known || (w.refused === known.refused ? w.ratio < known.ratio : w.refused);
    if (worse) worst.set(w.color, w);
  }
  return [...worst.values()].map(({ color, on, ratio, refused }) => {
    const what = `${COLOR_LABELS[color].label} on ${ON[on]}`;
    return {
      color,
      refused,
      text: refused
        ? `${what} can't be read: ${ratioText(ratio)}. It needs at least 3 : 1 to be saved.`
        : `${what} is hard to read: ${ratioText(ratio)}. 4.5 : 1 or more reads well.`,
    };
  });
}

export const NAME_ERRORS: Record<string, string> = {
  minLength: "Give the theme a name.",
  maxLength: `At most ${String(MAX_NAME)} characters.`,
  pattern: "The name has a character that can't be seen.",
};

export const FULL = `There are ${String(MAX_OWN)} themes of your own, as many as there can be. Delete one to make another.`;

export const FILE_ERRORS: Record<FileProblem, string> = {
  "too-large": "The file is over 8 KiB, more than a theme needs.",
  unreadable: "The browser can't read the file. Choose it again.",
  "no-theme": "This isn't a theme exported by Cassetta, or it is damaged.",
  newer: "This theme was exported by a newer version of Cassetta.",
  name: `The theme's name isn't one that Cassetta takes: 1 to ${String(MAX_NAME)} visible characters.`,
  colors: "The file doesn't hold exactly a theme's six colors, each as a # and six digits.",
};

export const DELETED =
  "This theme was deleted in the meantime, in another tab or on another device";
