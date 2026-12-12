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
