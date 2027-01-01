import { useId, useState, type SubmitEvent } from "react";
import { useLocation, useNavigate } from "react-router";

import type { Schemas } from "../../api/client";
import { FormMessage } from "../../components/form";
import { Segments } from "../../components/Segments";
import { Button, Skeleton } from "../../components/ui";
import { moves } from "../../motion/timing";
import { useShortcut } from "../../shortcuts/actions";
import {
  fixedKinds,
  isValidDate,
  isValidMonth,
  monthRange,
  overviewKinds,
  timeframeSearch,
  type CustomRange,
  type Timeframe,
  type TimeframeKind,
} from "../../timeframes";

const control =
  "border-control-border bg-surface text-fg aria-invalid:border-danger min-h-10 rounded-md border px-3 py-1.5 text-base md:min-h-9 md:text-sm";
// ROW is the picker's row (docs/design.md, Timeframe picker): the control, then the custom range to its right, centred
// together; on phones the control takes the width and the range wraps under it.
const ROW = "flex flex-wrap items-center justify-center gap-x-4 gap-y-2";
// FIELD is a label and its input: the label above on phones, before the input from 768 px.
const FIELD =
  "flex min-w-0 flex-1 flex-col gap-1 md:flex-none md:flex-row md:items-center md:gap-2";

function useGo() {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  return (tf: Timeframe) => void navigate({ pathname, search: `?${timeframeSearch(tf)}` });
}

// kindOnly is the address of a kind alone (for custom, this month).
function kindOnly(kind: TimeframeKind): string {
  return `?${new URLSearchParams({ timeframe: kind }).toString()}`;
}

function CustomRow({
  value,
  wholeMonths,
  slides = false,
}: {
  value: CustomRange;
  wholeMonths: boolean;
  slides?: boolean;
}) {
  const go = useGo();
  const cut = (d: string) => (wholeMonths ? d.slice(0, 7) : d);
  const [from, setFrom] = useState(cut(value.from));
  const [to, setTo] = useState(cut(value.to));
  const [error, setError] = useState<string | null>(null);
  const fromId = useId();
  const toId = useId();
  const errorId = useId();

  // A browser without date or month inputs shows a text box, so the values are checked here, not trusted.
  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    const valid = wholeMonths ? isValidMonth : isValidDate;
    if (!valid(from) || !valid(to)) {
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

  // Its animation has another name from 768 px, so a width across that would start it again.
  const [slid, setSlid] = useState(false);
  const type = wholeMonths ? "month" : "date";
  const invalid = error ? ({ "aria-invalid": true, "aria-describedby": errorId } as const) : {};
  const suffix = wholeMonths ? " month" : "";
  // The form is one of the row's items; an entry error is the row's own last line, so the control never moves.
  return (
    <>
      <form
        onSubmit={submit}
        aria-label="Custom range"
        data-slide-in={(slides && !slid) || undefined}
        onAnimationEnd={() => {
          setSlid(true);
        }}
        className="flex w-full flex-wrap items-end gap-2 md:w-auto md:flex-nowrap md:items-center"
      >
        <div className={FIELD}>
          <label htmlFor={fromId} className="text-[0.8125rem] font-medium">
            From{suffix}
          </label>
          <input
            id={fromId}
            type={type}
            value={from}
            {...invalid}
            onChange={(e) => {
              setFrom(e.target.value);
            }}
            className={control}
          />
        </div>
        <div className={FIELD}>
          <label htmlFor={toId} className="text-[0.8125rem] font-medium">
            To{suffix}
          </label>
          <input
            id={toId}
            type={type}
            value={to}
            {...invalid}
            onChange={(e) => {
              setTo(e.target.value);
            }}
            className={control}
          />
        </div>
        <Button type="submit" variant="secondary" className="min-h-10 md:min-h-9">
          Apply
        </Button>
      </form>
      {error && (
        <div className="flex basis-full justify-center">
          <FormMessage id={errorId}>{error}</FormMessage>
        </div>
      )}
    </>
  );
}

// useSteps gives the shortcuts for the time frames beside this one (ADR-0036). A custom range has dates to enter, so no key leads to it; from it, the previous one
// is the last of the others.
function useSteps(viewer: Schemas["Viewer"], value: Timeframe) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const fixed = fixedKinds(viewer);
  const custom = value.kind === "custom";
  const at = custom ? fixed.length : fixed.findIndex(([kind]) => kind === value.kind);
  const steps = fixed.length > (custom ? 0 : 1);
  const step = (by: -1 | 1) => {
    if (!steps) return undefined;
    const to = fixed[at + by];
    if (!to) return null;
    return () => {
      void navigate({ pathname, search: kindOnly(to[0]) });
      return to[2];
    };
  };
  useShortcut("overview.previous", step(-1));
  useShortcut("overview.next", step(1));
}

// TimeframePicker chooses the top lists' timeframe (docs/design.md): one segmented control of links, Day, Week,
// Month and Year (the rolling last 24 hours, 7, 30 and 365 days, each segment's title naming its window), All and
// Custom, and for Custom the range to its right, on the same row. On phones the segments share the width. Only the viewer's kinds show; the address
// holds the choice, so back, reload and shared links keep it.
export function TimeframePicker({
  viewer,
  value,
}: {
  viewer: Schemas["Viewer"];
  value: Timeframe;
}) {
  const { pathname } = useLocation();
  useSteps(viewer, value);
  // The range slides in for as long as it is the one that was there when Custom was chosen on this page: another range (Apply) is there at once.
  const range = value.kind === "custom" ? `${value.from}/${value.to}` : null;
  const [before, setBefore] = useState(range);
  const [slides, setSlides] = useState(false);
  if (before !== range) {
    setBefore(range);
    setSlides(before === null && moves("enter"));
  }
  return (
    <div className={ROW} data-geometry="picker">
      <Segments
        label="Timeframe"
        items={overviewKinds(viewer).map(([kind, label, long]) => ({
          key: kind,
          to: { pathname, search: kindOnly(kind) },
          label,
          title: long,
          current: value.kind === kind,
        }))}
      />
      {value.kind === "custom" && (
        <CustomRow
          key={range}
          slides={slides}
          value={value}
          wholeMonths={viewer.customRangeWholeMonths}
        />
      )}
    </div>
  );
}

// PickerSkeleton is the picker's loading layout: a track as tall as the real one with as many segments as the viewer
// will get, and the custom range when the address's kind is custom (known before anything loads), hidden and inert.
export function PickerSkeleton({
  segments,
  custom,
  wholeMonths = false,
}: {
  segments: number;
  custom: boolean;
  wholeMonths?: boolean;
}) {
  return (
    <div className={ROW} data-geometry="picker">
      <div className="flex w-full justify-center md:w-auto">
        <div className="bg-surface-2 flex w-full gap-0.5 rounded-lg p-[0.1875rem] md:w-auto">
          {Array.from({ length: segments }, (_, i) => (
            <Skeleton
              key={i}
              name="picker-segment"
              className="h-8 flex-1 rounded-md md:w-14 md:flex-none"
            />
          ))}
        </div>
      </div>
      {custom && (
        <div aria-hidden="true" inert data-skeleton="picker-custom" className="w-full md:w-auto">
          <CustomRow value={{ kind: "custom", from: "", to: "" }} wholeMonths={wholeMonths} />
        </div>
      )}
    </div>
  );
}
