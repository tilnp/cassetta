import { useEffect, type ReactNode } from "react";
import { useHref, useLinkClickHandler, useNavigate } from "react-router";

import { ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Segments, SegmentsSkeleton } from "../../components/Segments";
import { PeriodPicker } from "./PeriodPicker";
import {
  dayAndMonth,
  periodRange,
  periodTitle,
  status,
  step,
  switchKind,
  type Offer,
  type Period,
  type RewindKind,
} from "./periods";

const KINDS: readonly (readonly [RewindKind, string])[] = [
  ["week", "Week"],
  ["month", "Month"],
  ["year", "Year"],
  ["all-time", "All time"],
];

function Kinds({ period, offers }: { period: Period; offers: Offer[] }) {
  const items = KINDS.flatMap(([kind, label]) => {
    const offer = offers.find((o) => o.kind === kind);
    if (!offer) return [];
    const current = kind === period.kind;
    const to = current ? period : switchKind(period, offer);
    return [{ key: kind, to: `/rewind/${to.address}`, label, title: periodTitle(to), current }];
  });
  return <Segments label="Kind of period" items={items} />;
}

const STEP =
  "border-control-border bg-surface text-fg grid size-9 place-items-center rounded-md border transition-colors pointer-coarse:size-10";

// Step is one of the stepper's two arrows; at an end it stays in its place as a disabled link: the same element, so it keeps the
// focus if it led there, though no longer a tab stop.
function Step({
  name,
  to,
  offers,
  children,
}: {
  name: string;
  to: Period | null;
  offers: Offer[];
  children: ReactNode;
}) {
  const address = `/rewind/${to?.address ?? ""}`;
  const href = useHref(address);
  const follow = useLinkClickHandler(address);
  const upcoming = to && status(to, offers) === "upcoming" ? ", upcoming" : "";
  const label = to ? `${name}: ${periodTitle(to)}${upcoming}` : name;
  const link = to
    ? { href, title: label, onClick: follow }
    : { role: "link", "aria-disabled": true, tabIndex: -1 };
  return (
    <a
      {...link}
      aria-label={label}
      className={`${STEP} ${to ? "hover:bg-surface-2" : "cursor-not-allowed opacity-40"}`}
    >
      {children}
    </a>
  );
}

// TAKEN are the places that have a use of their own for the arrow keys.
const TAKEN =
  "input, textarea, select, [contenteditable], [role=menu], [role=listbox], [role=grid], [role=dialog]";

// useArrows steps with the left and right arrow keys, unless something else has a use for them: a field, a menu, a chart, a dialog
// (the picker too), a modifier.
function useArrows(previous: string | undefined, next: string | undefined) {
  const navigate = useNavigate();
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
      if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.repeat)
        return;
      if (e.target instanceof Element && e.target.closest(TAKEN)) return;
      if (document.querySelector("dialog[open], [role=dialog]")) return;
      const to = e.key === "ArrowLeft" ? previous : next;
      if (to === undefined) return;
      e.preventDefault();
      void navigate(`/rewind/${to}`);
    };
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [previous, next, navigate]);
}

function Stepper({ period, offers }: { period: Period; offers: Offer[] }) {
  const previous = step(period, -1, offers);
  const next = step(period, 1, offers);
  useArrows(previous?.address, next?.address);
  return (
    <nav aria-label="Previous and next period" className="flex gap-1.5">
      <Step name="Previous" to={previous} offers={offers}>
        <ChevronLeftIcon />
      </Step>
      <Step name="Next" to={next} offers={offers}>
        <ChevronRightIcon />
      </Step>
    </nav>
  );
}

function StepperSkeleton() {
  return (
    <div aria-hidden="true" className="flex gap-1.5">
      <span className={`${STEP} border-border`} />
      <span className={`${STEP} border-border`} />
    </div>
  );
}

// RewindHeader names the period and leads to others (docs/design.md, Rewind): its title, the steps to the periods beside it, the
// last of them the upcoming one, and the kinds; the title opens the picker. On phones it stays at the top while the page scrolls. Without offers it is
// its own loading layout; kinds are those the viewer may open.
export function RewindHeader({
  period,
  offers,
  kinds = [],
  until = null,
}: {
  period: Period;
  offers: Offer[] | undefined;
  kinds?: RewindKind[];
  // until is the day a year's preview runs to (ADR-0033).
  until?: string | null;
}) {
  const upcoming = offers && status(period, offers) === "upcoming";
  return (
    <div
      data-geometry="rewind-header"
      className="bg-bg sticky top-0 z-20 -mx-4 -mt-6 flex flex-wrap items-center gap-x-3 gap-y-2 px-4 pt-4 pb-3 md:relative md:m-0 md:gap-x-6 md:p-0"
    >
      <div className="min-w-0 flex-1">
        <PeriodPicker period={period} offers={offers} />
        {/* Kept in place when empty, so the header is as tall for every period. */}
        <p className="text-muted flex min-h-5 items-center gap-2 text-[0.8125rem] leading-5">
          {periodRange(period)}
          {until && `Preview up to ${dayAndMonth(until)}`}
          {upcoming && (
            <span className="border-control-border rounded-sm border border-dashed px-1.5 leading-4">
              Upcoming
            </span>
          )}
        </p>
      </div>
      {period.kind !== "all-time" &&
        (offers ? <Stepper period={period} offers={offers} /> : <StepperSkeleton />)}
      <div className="w-full md:w-auto">
        {offers ? (
          <Kinds period={period} offers={offers} />
        ) : (
          <SegmentsSkeleton
            labels={KINDS.filter(([k]) => kinds.includes(k)).map(([, label]) => label)}
          />
        )}
      </div>
    </div>
  );
}
