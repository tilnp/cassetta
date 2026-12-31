const count = new Intl.NumberFormat("en");

export function formatCount(n: number): string {
  return count.format(n);
}

// Part of a figure: a number, which may count up (motion/Count.tsx), or words, which don't.
export type Part = number | string;

// partsText is what a figure says.
export function partsText(parts: readonly Part[]): string {
  return parts.map((p) => (typeof p === "number" ? formatCount(p) : p)).join("");
}

// formatDateTime shows an instant in the zone statistics use (Settings.timezone), 24-hour; the browser's zone if
// that one is unknown to it.
export function formatDateTime(iso: string, timeZone?: string): string {
  const options: Intl.DateTimeFormatOptions = {
    dateStyle: "medium",
    timeStyle: "short",
    hourCycle: "h23",
  };
  try {
    return new Intl.DateTimeFormat("en", { ...options, timeZone }).format(new Date(iso));
  } catch {
    return new Intl.DateTimeFormat("en", options).format(new Date(iso));
  }
}

// formatWait says how long a Retry-After is, rounded up to whole minutes from 90 seconds on.
export function formatWait(seconds: number): string {
  if (seconds < 90) return seconds === 1 ? "1 second" : `${String(seconds)} seconds`;
  const minutes = Math.ceil(seconds / 60);
  return `${String(minutes)} minutes`;
}
