import { refusedColors } from "./check";
import { COLOR_NAMES, type Colors } from "./colors";
import { isHex } from "./contrast";

// A theme of one's own (ADR-0035): the admin's are in the database, a guest's in this browser. The rules are the server's too
// (internal/domain/theme).
export interface OwnTheme {
  id: string;
  name: string;
  colors: Colors;
}

export const MAX_OWN = 20;
export const MAX_NAME = 40;

export const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

export const hasExactly = (v: Record<string, unknown>, names: readonly string[]) =>
  Object.keys(v).length === names.length && names.every((n) => Object.hasOwn(v, n));

// isName: 1 to 40 characters without white space around them, and none that nobody sees or that breaks the line.
export const isName = (v: unknown): v is string =>
  typeof v === "string" &&
  v !== "" &&
  v.trim() === v &&
  Array.from(v).length <= MAX_NAME &&
  !/[\p{Cc}\p{Cf}\p{Cs}\p{Zl}\p{Zp}]/u.test(v);

export const isId = (v: unknown): v is string => typeof v === "string" && /^[0-9a-f]{16}$/.test(v);

// readColors is what v holds when it is exactly six colors, as an object of its own.
export function readColors(v: unknown): Colors | undefined {
  if (!isObject(v) || !hasExactly(v, COLOR_NAMES) || !COLOR_NAMES.every((n) => isHex(v[n])))
    return undefined;
  return Object.fromEntries(COLOR_NAMES.map((n) => [n, v[n]])) as Colors;
}

export function readOwnTheme(v: unknown): OwnTheme | undefined {
  if (!isObject(v) || !hasExactly(v, ["id", "name", "colors"])) return undefined;
  const { id, name } = v;
  const colors = readColors(v.colors);
  if (!isId(id) || !isName(name) || !colors || refusedColors(colors).length > 0) return undefined;
  return { id, name, colors };
}

// newId is for a theme that this browser keeps; crypto.randomUUID isn't there over plain HTTP.
export const newId = () =>
  [...crypto.getRandomValues(new Uint8Array(8))]
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
