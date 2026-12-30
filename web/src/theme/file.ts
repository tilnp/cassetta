import type { Colors } from "./colors";
import { hasExactly, isName, isObject, readColors } from "./own";

// A theme as a file (ADR-0035): JSON with a format, its version, the name and the six colors.
const FORMAT = "cassetta-theme";
const VERSION = 1;
export const FILE_LIMIT = 8 * 1024; // bytes; a theme needs about 300

interface Named {
  name: string;
  colors: Colors;
}

export const themeFile = ({ name, colors }: Named) =>
  new Blob([`${JSON.stringify({ format: FORMAT, version: VERSION, name, colors }, null, 2)}\n`], {
    type: "application/json",
  });

export function fileName(theme: string): string {
  const name = theme.replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "");
  return `cassetta-theme${name && `-${name}`}.json`;
}

// Why a file isn't imported. None of them says what the file holds.
export type FileProblem = "too-large" | "unreadable" | "no-theme" | "newer" | "name" | "colors";

// readThemeFile takes nothing from a file but a name and six colors, each checked like what the server stores. The file may be anybody's: it is refused as a
// whole for anything it has too much, too little or in another way than Cassetta writes it.
export async function readThemeFile(file: Blob): Promise<Named | FileProblem> {
  if (file.size > FILE_LIMIT) return "too-large";
  let bytes: ArrayBuffer;
  try {
    bytes = await file.arrayBuffer();
  } catch {
    return "unreadable";
  }
  let v: unknown;
  try {
    v = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
  } catch {
    return "no-theme";
  }
  if (!isObject(v) || v["format"] !== FORMAT) return "no-theme";
  const { version, name } = v;
  if (typeof version !== "number" || !Number.isInteger(version) || version < VERSION)
    return "no-theme";
  if (version > VERSION) return "newer";
  if (!hasExactly(v, ["format", "version", "name", "colors"])) return "no-theme";
  if (!isName(name)) return "name";
  const colors = readColors(v["colors"]);
  return colors ? { name, colors } : "colors";
}
