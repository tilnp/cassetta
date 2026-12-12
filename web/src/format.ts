const count = new Intl.NumberFormat("en");

export function formatCount(n: number): string {
  return count.format(n);
}

// formatDuration shows listening time in hours (minutes too below 100 h, minutes alone below an hour).
export function formatDuration(ms: number): string {
  const minutes = Math.floor(ms / 60_000);
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  if (hours === 0) return `${String(minutes)} min`;
  if (hours >= 100 || rest === 0) return `${formatCount(hours)} h`;
  return `${String(hours)} h ${String(rest)} min`;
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
