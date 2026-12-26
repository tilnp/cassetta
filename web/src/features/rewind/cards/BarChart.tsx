import { useId, useRef, useState, type KeyboardEvent } from "react";

import { plays } from "../../home/TopList";

export interface Bar {
  key: string;
  name: string; // "March 2025"
  tick: string; // under the bar; empty for none
  plays: number;
  detail?: readonly [track: string, artist: string] | undefined;
  soFar?: boolean; // its time isn't over
}

const nameOf = (b: Bar) => (b.soFar ? `${b.name} so far` : b.name);

const KEYS: Record<string, (i: number, n: number) => number> = {
  ArrowLeft: (i) => i - 1,
  ArrowRight: (i) => i + 1,
  Home: () => 0,
  End: (_, n) => n - 1,
};

// BarChart is plays per part of a period (ADR-0005, our own): the busiest bar in the accent, the others grey. The line above says
// what a bar is, the busiest one's until another is pointed at, tapped or reached with the arrow keys. One tab stop, as the
// heatmap has: a list of options whose names carry the same, so neither colour nor height is the only cue.
export function BarChart({ label, bars, peak }: { label: string; bars: Bar[]; peak: number }) {
  const id = useId();
  const list = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState<number | null>(null);
  const [hovered, setHovered] = useState<number | null>(null);
  const shown = bars[hovered ?? active ?? peak] ?? bars[peak];
  const most = Math.max(1, ...bars.map((b) => b.plays));
  const at = active ?? peak;

  function onKeyDown(e: KeyboardEvent) {
    if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const to = KEYS[e.key]?.(at, bars.length);
    if (to === undefined) return;
    e.preventDefault();
    setHovered(null);
    setActive(Math.min(Math.max(to, 0), bars.length - 1));
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-1.5">
      <p
        aria-hidden="true"
        data-readout
        title={shown && [nameOf(shown), plays(shown.plays), ...(shown.detail ?? [])].join(" · ")}
        className="truncate text-[0.8125rem] leading-4"
      >
        {shown && (
          <>
            <span className="font-medium">{nameOf(shown)}</span>
            <span className="text-muted">
              {" · "}
              {plays(shown.plays)}
              {shown.detail && ` · ${shown.detail.join(" · ")}`}
            </span>
          </>
        )}
      </p>
      <div
        ref={list}
        role="listbox"
        aria-label={label}
        aria-orientation="horizontal"
        aria-activedescendant={`${id}-${String(at)}`}
        tabIndex={0}
        onKeyDown={onKeyDown}
        onMouseLeave={() => {
          setHovered(null);
        }}
        className="flex min-h-0 flex-1 gap-0.5 rounded-sm"
      >
        {bars.map((b, i) => (
          <div
            key={b.key}
            id={`${id}-${String(i)}`}
            role="option"
            tabIndex={-1}
            aria-selected={i === at}
            aria-label={`${nameOf(b)}: ${plays(b.plays)}${b.detail ? `, ${b.detail.join(" by ")}` : ""}`}
            onMouseEnter={() => {
              setHovered(i);
            }}
            onMouseDown={(e) => {
              // A click picks the bar and keeps the focus on the chart (one tab stop).
              e.preventDefault();
              list.current?.focus();
            }}
            onClick={() => {
              setActive(i);
            }}
            onKeyDown={onKeyDown}
            className="group flex min-w-0 flex-1 flex-col items-center"
          >
            <span className="border-border flex min-h-0 w-full flex-1 items-end justify-center border-b">
              <span
                data-bar
                style={{ height: `${String((100 * b.plays) / most)}%` }}
                className={`w-full max-w-6 rounded-t-sm ${b.plays > 0 ? "min-h-0.5" : ""} ${
                  i === peak ? "bg-accent" : "bg-control-border group-hover:bg-fg"
                } ${active === i && i !== peak ? "bg-fg" : ""}`}
              />
            </span>
          </div>
        ))}
      </div>
      {/* Beside the options, not in them: what an option shows would have to be part of its name. */}
      <div aria-hidden="true" data-ticks className="-mt-1.5 flex gap-0.5">
        {bars.map((b) => (
          <span key={b.key} className="flex min-w-0 flex-1 flex-col items-center">
            <span className="text-muted flex h-4 w-0 justify-center text-[0.6875rem] leading-4 whitespace-nowrap">
              {b.tick}
            </span>
            {b.soFar && (
              <span className="text-muted flex h-3 w-0 justify-center text-[0.6875rem] leading-3 whitespace-nowrap">
                so far
              </span>
            )}
          </span>
        ))}
      </div>
    </div>
  );
}

// every is which of n bars are named: all of up to eight, else every nth of them, so the names (years) never touch, on the narrowest
// phone either.
export function every(n: number): number {
  return n <= 8 ? 1 : Math.ceil(n / 8);
}
