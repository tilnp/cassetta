import type { Colors } from "./colors";

// The built-in themes, in the order they are listed (ADR-0035, docs/design.md): with Automatic before them, in pairs. They can't be changed or removed.
export interface BuiltIn {
  id: string;
  name: string;
  colors: Colors;
  min?: number; // the contrast of its calculated texts, when it isn't WCAG AA's
}

const colors = (
  background: string,
  surface: string,
  border: string,
  text: string,
  mutedText: string,
  accent: string,
): Colors => ({ background, surface, border, text, mutedText, accent });

// Automatic follows the system: DEFAULT_LIGHT or DEFAULT_DARK.
export const AUTOMATIC = "automatic";
export const AUTOMATIC_NAME = "Automatic (system)";

// The two defaults. Their other colors aren't calculated: every token is written down in src/styles/index.css.
export const DEFAULT_LIGHT: BuiltIn = {
  id: "default-light",
  name: "Default light",
  colors: colors("#f6f4f0", "#ffffff", "#e1dcd4", "#1b1916", "#5b554e", "#b3410e"),
};
export const DEFAULT_DARK: BuiltIn = {
  id: "default-dark",
  name: "Default dark",
  colors: colors("#121110", "#1a1917", "#2f2c28", "#f3efe9", "#a39c93", "#ff8f57"),
};

export const BUILT_IN: readonly BuiltIn[] = [
  DEFAULT_LIGHT,
  DEFAULT_DARK,
  {
    id: "midnight",
    name: "Midnight",
    colors: colors("#0a0f1a", "#111a2b", "#22304a", "#e9effb", "#94a2bd", "#5fa8ff"),
  },
  {
    id: "violet",
    name: "Violet",
    colors: colors("#14101f", "#1d1730", "#352b52", "#f1ecfb", "#a99fc4", "#c08cff"),
  },
  {
    id: "moss",
    name: "Moss",
    colors: colors("#0e140c", "#161f13", "#2a3824", "#edf4e8", "#9bab90", "#9ccc5a"),
  },
  {
    id: "rose",
    name: "Rose",
    colors: colors("#1b0f14", "#27151d", "#432633", "#f9eaf0", "#b894a2", "#ff7fa8"),
  },
  {
    id: "graphite",
    name: "Graphite",
    colors: colors("#101214", "#181b1e", "#2c3135", "#eef1f3", "#99a1a8", "#2fd0b0"),
  },
  {
    id: "sand",
    name: "Sand",
    colors: colors("#fbf8e6", "#fffef6", "#e6dfb8", "#232010", "#5f5a3c", "#7a6200"),
  },
  {
    id: "mint",
    name: "Mint",
    colors: colors("#edf7f2", "#ffffff", "#c9e2d6", "#10231b", "#4a6358", "#0f6e50"),
  },
  {
    id: "high-contrast-light",
    name: "High contrast light",
    colors: colors("#ffffff", "#ffffff", "#767676", "#000000", "#333333", "#0036b3"),
    min: 7,
  },
  {
    id: "high-contrast-dark",
    name: "High contrast dark",
    colors: colors("#000000", "#0b0b0b", "#6e6e6e", "#ffffff", "#d6d6d6", "#ffd84a"),
    min: 7,
  },
];

export const builtIn = (id: unknown) => BUILT_IN.find((t) => t.id === id);
