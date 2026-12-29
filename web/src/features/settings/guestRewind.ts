import type { Schemas } from "../../api/client";

type GuestRewind = Schemas["GuestRewind"];

// The kinds of Rewind with a lookback, coarse to fine, and how many days one period is on average.
export const REWIND_KINDS = [
  { kind: "year", label: "Year", back: "Years back", every: "Every year", days: 365.25 },
  { kind: "month", label: "Month", back: "Months back", every: "Every month", days: 365.25 / 12 },
  { kind: "week", label: "Week", back: "Weeks back", every: "Every week", days: 7 },
] as const;

export type RewindKind = (typeof REWIND_KINDS)[number]["kind"];

// KindDraft is a kind as the form holds it: the lookback is the field's text until it is sent.
export interface KindDraft {
  enabled: boolean;
  unlimited: boolean;
  lookback: string;
}

// RewindDraft has every field on its own, so each is a choice of its own (useChoices).
export type RewindDraft = Omit<GuestRewind, RewindKind> & {
  [K in RewindKind as `${K}.enabled` | `${K}.unlimited`]: boolean;
} & { [K in RewindKind as `${K}.lookback`]: string };

// What guests may see of Rewind on a new installation (ADR-0034), shown until the settings load.
const DEFAULTS: GuestRewind = {
  year: { enabled: true, unlimited: false, lookback: 5 },
  month: { enabled: true, unlimited: false, lookback: 12 },
  week: { enabled: false, unlimited: false, lookback: 4 },
  allTime: false,
  singleDays: false,
  listeningHabits: false,
};

export function draftOf(stored: GuestRewind = DEFAULTS): RewindDraft {
  const { year, month, week, ...details } = stored;
  return {
    ...details,
    "year.enabled": year.enabled,
    "year.unlimited": year.unlimited,
    "year.lookback": String(year.lookback),
    "month.enabled": month.enabled,
    "month.unlimited": month.unlimited,
    "month.lookback": String(month.lookback),
    "week.enabled": week.enabled,
    "week.unlimited": week.unlimited,
    "week.lookback": String(week.lookback),
  };
}

export function kindOf(draft: RewindDraft, kind: RewindKind): KindDraft {
  return {
    enabled: draft[`${kind}.enabled`],
    unlimited: draft[`${kind}.unlimited`],
    lookback: draft[`${kind}.lookback`],
  };
}

// rewindOf is what is sent. The browser checks the fields that are in use before the form is submitted; the text of
// one that isn't (the kind is off, or every period is open) may be anything, so an unusable one keeps the stored
// number.
export function rewindOf(draft: RewindDraft, stored: GuestRewind): GuestRewind {
  const kind = (k: RewindKind) => {
    const { lookback, ...rest } = kindOf(draft, k);
    return { ...rest, lookback: lookbackOf(lookback) ?? stored[k].lookback };
  };
  return {
    year: kind("year"),
    month: kind("month"),
    week: kind("week"),
    allTime: draft.allTime,
    singleDays: draft.singleDays,
    listeningHabits: draft.listeningHabits,
  };
}

// lookbackOf reads a field's text as the browser does, which also takes 1.0, 0007 and 1e2 for whole numbers.
function lookbackOf(text: string): number | undefined {
  const n = Number(text);
  return text.trim() !== "" && Number.isInteger(n) && n >= 0 && n <= 999 ? n : undefined;
}

// finerReachesFurther: guests may open periods of a finer kind from before those of a coarser one, or while the
// coarser one is off, so they can rebuild most of a period that isn't open (ADR-0034, accepted: a warning only).
// It compares average lengths, not dates, so the answer doesn't change with the day.
export function finerReachesFurther(draft: RewindDraft): boolean {
  const reaches = REWIND_KINDS.map(({ kind, days }) => {
    const { enabled, unlimited, lookback } = kindOf(draft, kind);
    if (!enabled) return -1;
    return unlimited ? Infinity : (lookbackOf(lookback) ?? 0) * days;
  });
  return reaches.some((reach, i) => reaches.slice(0, i).some((coarser) => reach > coarser + 0.01));
}
