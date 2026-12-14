import { useId, useState, type SubmitEvent } from "react";
import { Link, useLocation, useNavigate } from "react-router";

import type { Schemas } from "../../api/client";
import { FormMessage } from "../../components/form";
import { ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Button, Skeleton } from "../../components/ui";
import {
  canStepNext,
  isValidAnchor,
  type PickerRow,
  monthRange,
  step,
  timeframeSearch,
  type Anchored,
  type AnchoredKind,
  type CustomRange,
  type Timeframe,
  type TimeframeKind,
} from "../../timeframes";

// The segments in their groups (docs/design.md): rolling | calendar | all | custom. Every visible name is the
// accessible name too (WCAG 2.5.3), so the rolling ones read "7 days" rather than "7d".
const GROUPS: readonly (readonly (readonly [TimeframeKind, string])[])[] = [
  [
    ["last-7-days", "7 days"],
    ["last-30-days", "30 days"],
    ["last-365-days", "365 days"],
  ],
  [
    ["day", "Day"],
    ["week", "Week"],
    ["month", "Month"],
    ["year", "Year"],
  ],
  [["all-time", "All"]],
  [["custom", "Custom"]],
];

// The phone's select (docs/design.md): the same kinds in optgroups, named in full.
const OPTGROUPS: readonly (readonly [string, readonly (readonly [TimeframeKind, string])[]])[] = [
  [
    "Rolling",
    [
      ["last-7-days", "Last 7 days"],
      ["last-30-days", "Last 30 days"],
      ["last-365-days", "Last 365 days"],
    ],
  ],
  [
    "Calendar",
    [
      ["day", "Any day"],
      ["week", "Any week"],
      ["month", "Any month"],
      ["year", "Any year"],
    ],
  ],
  [
    "Other",
    [
      ["all-time", "All time"],
      ["custom", "Custom range"],
    ],
  ],
];

const UNITS: Record<AnchoredKind, { name: string; input: string }> = {
  day: { name: "day", input: "date" },
  week: { name: "week", input: "week" },
  month: { name: "month", input: "month" },
  year: { name: "year", input: "number" },
};

const segment =
  "flex min-h-8 items-center rounded-md px-3 text-[13px] font-medium transition-colors";
const control =
  "border-control-border bg-surface text-fg min-h-10 rounded-md border px-3 py-1.5 text-base md:min-h-9 md:text-sm";
const iconButton =
  "text-muted hover:text-fg hover:bg-surface-2 flex size-10 shrink-0 items-center justify-center rounded-md disabled:cursor-not-allowed disabled:opacity-40 md:size-9";

function useGo() {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  return (tf: Timeframe) => void navigate({ pathname, search: `?${timeframeSearch(tf)}` });
}

// kindOnly is the address of a kind alone: its current period (or, for custom, this month).
function kindOnly(kind: TimeframeKind): string {
  return `?${new URLSearchParams({ timeframe: kind }).toString()}`;
}

function Stepper({ value, today }: { value: Anchored; today: string }) {
  const go = useGo();
  const id = useId();
  const unit = UNITS[value.kind];
  const label = unit.name.charAt(0).toUpperCase() + unit.name.slice(1);
  // The input holds a draft until it is committed (Enter or leaving it): typing a date's segments passes through other
  // whole values, which must not each be a jump. A new period from elsewhere (the arrows, back) replaces the draft.
  const [draft, setDraft] = useState(value.anchor);
  const [shown, setShown] = useState(value.anchor);
  if (shown !== value.anchor) {
    setShown(value.anchor);
    setDraft(value.anchor);
  }
  function commit() {
    if (draft === value.anchor) return;
    if (isValidAnchor(value.kind, draft)) go({ kind: value.kind, anchor: draft });
    else setDraft(value.anchor);
  }
  return (
    <form
      className="flex w-full items-center gap-1 md:w-auto"
      onSubmit={(e) => {
        e.preventDefault();
        commit();
      }}
    >
      <button
        type="button"
        className={iconButton}
        aria-label={`Previous ${unit.name}`}
        onClick={() => {
          go(step(value, -1));
        }}
      >
        <ChevronLeftIcon />
      </button>
      <label htmlFor={id} className="sr-only">
        {label}
      </label>
      <input
        id={id}
        type={unit.input}
        value={draft}
        min={value.kind === "year" ? 1 : undefined}
        max={value.kind === "year" ? 9999 : undefined}
        className={`${control} min-w-0 flex-1 text-center md:w-44 md:flex-none`}
        onChange={(e) => {
          setDraft(e.target.value);
        }}
        onBlur={commit}
      />
      <button
        type="button"
        className={iconButton}
        aria-label={`Next ${unit.name}`}
        disabled={!canStepNext(value, today)}
        onClick={() => {
          go(step(value, 1));
        }}
      >
        <ChevronRightIcon />
      </button>
    </form>
  );
}

function CustomRow({ value, wholeMonths }: { value: CustomRange; wholeMonths: boolean }) {
  const go = useGo();
  const cut = (d: string) => (wholeMonths ? d.slice(0, 7) : d);
  const [from, setFrom] = useState(cut(value.from));
  const [to, setTo] = useState(cut(value.to));
  const [error, setError] = useState<string | null>(null);
  const fromId = useId();
  const toId = useId();

  // A browser without date or month inputs shows a text box, so the values are checked here, not trusted.
  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    const unit = wholeMonths ? "month" : "day";
    if (!isValidAnchor(unit, from) || !isValidAnchor(unit, to)) {
      setError(
        wholeMonths
          ? "Enter both months as YYYY-MM, e.g. 2025-03."
          : "Enter both dates as YYYY-MM-DD, e.g. 2025-03-14.",
      );
      return;
    }
    if (to < from) {
      setError("The range ends before it starts.");
      return;
    }
    setError(null);
    go({ kind: "custom", ...(wholeMonths ? monthRange(from, to) : { from, to }) });
  }

  const type = wholeMonths ? "month" : "date";
  const suffix = wholeMonths ? " month" : "";
  return (
    <form onSubmit={submit} className="flex w-full flex-col gap-2 md:w-auto">
      <div className="flex flex-wrap items-end gap-2">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <label htmlFor={fromId} className="text-[13px] font-medium">
            From{suffix}
          </label>
          <input
            id={fromId}
            type={type}
            value={from}
            onChange={(e) => {
              setFrom(e.target.value);
            }}
            className={control}
          />
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <label htmlFor={toId} className="text-[13px] font-medium">
            To{suffix}
          </label>
          <input
            id={toId}
            type={type}
            value={to}
            onChange={(e) => {
              setTo(e.target.value);
            }}
            className={control}
          />
        </div>
        <Button type="submit" variant="secondary" className="min-h-10 md:min-h-9">
          Apply
        </Button>
      </div>
      {error && <FormMessage>{error}</FormMessage>}
    </form>
  );
}

// TimeframePicker chooses the top lists' timeframe (docs/design.md): a segmented control of links on wider screens,
// a native select on phones, then the stepper for an anchored kind or the custom row. Only the viewer's kinds show;
// the address holds the choice, so back, reload and shared links keep it.
export function TimeframePicker({
  viewer,
  value,
}: {
  viewer: Schemas["Viewer"];
  value: Timeframe;
}) {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const allowed = new Set(viewer.timeframes);
  const selectId = useId();
  return (
    <div className="flex flex-col items-center gap-3" data-geometry="picker">
      <nav aria-label="Timeframe" className="hidden flex-wrap justify-center gap-2 md:flex">
        {GROUPS.map((group) => group.filter(([k]) => allowed.has(k)))
          .filter((group) => group.length > 0)
          .map((group) => (
            <ul key={group[0]?.[0]} className="bg-surface-2 flex gap-0.5 rounded-lg p-[3px]">
              {group.map(([kind, label]) => {
                const current = value.kind === kind;
                return (
                  <li key={kind}>
                    <Link
                      to={{ pathname, search: kindOnly(kind) }}
                      aria-current={current ? "true" : undefined}
                      className={`${segment} ${current ? "bg-accent-soft text-accent" : "text-muted hover:text-fg"}`}
                    >
                      {label}
                    </Link>
                  </li>
                );
              })}
            </ul>
          ))}
      </nav>
      <div className="w-full md:hidden">
        <label htmlFor={selectId} className="sr-only">
          Timeframe
        </label>
        <select
          id={selectId}
          value={value.kind}
          className={`${control} w-full`}
          onChange={(e) => {
            void navigate({ pathname, search: kindOnly(e.target.value as TimeframeKind) });
          }}
        >
          {OPTGROUPS.map(([name, kinds]) => {
            const shown = kinds.filter(([k]) => allowed.has(k));
            return (
              shown.length > 0 && (
                <optgroup key={name} label={name}>
                  {shown.map(([kind, label]) => (
                    <option key={kind} value={kind}>
                      {label}
                    </option>
                  ))}
                </optgroup>
              )
            );
          })}
        </select>
      </div>
      {"anchor" in value && <Stepper value={value} today={viewer.today} />}
      {value.kind === "custom" && (
        <CustomRow
          key={`${value.from}/${value.to}`}
          value={value}
          wholeMonths={viewer.customRangeWholeMonths}
        />
      )}
    </div>
  );
}

// PickerSkeleton is the picker's loading layout: as many segments as the viewer will get, the phone's select, and the
// row the address's kind shows (known before anything loads): the stepper, or the custom row itself, hidden and inert.
export function PickerSkeleton({
  segments,
  row,
  wholeMonths = false,
}: {
  segments: number;
  row: PickerRow;
  wholeMonths?: boolean;
}) {
  return (
    <div className="flex flex-col items-center gap-3" data-geometry="picker">
      <div className="hidden flex-wrap justify-center gap-0.5 md:flex">
        {Array.from({ length: segments }, (_, i) => (
          <Skeleton key={i} name="picker-segment" className="h-[38px] w-16 rounded-md" />
        ))}
      </div>
      <Skeleton name="picker-select" className="h-10 w-full rounded-md md:hidden" />
      {row === "stepper" && (
        <Skeleton name="picker-stepper" className="h-10 w-full rounded-md md:h-9 md:w-60" />
      )}
      {row === "custom" && (
        <div aria-hidden="true" inert data-skeleton="picker-custom" className="w-full md:w-auto">
          <CustomRow value={{ kind: "custom", from: "", to: "" }} wholeMonths={wholeMonths} />
        </div>
      )}
    </div>
  );
}
