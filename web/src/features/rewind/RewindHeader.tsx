import type { ReactNode } from "react";
import { Link } from "react-router";

import { ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Segments, SegmentsSkeleton } from "../../components/Segments";
import { PeriodPicker } from "./PeriodPicker";
import { formatDay } from "../../timeframes";
import {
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

// Step is one of the stepper's two arrows; at an end it stays in its place as a disabled link.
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
  if (!to) {
    return (
      <span
        role="link"
        aria-disabled="true"
        aria-label={name}
        className={`${STEP} cursor-not-allowed opacity-40`}
      >
        {children}
      </span>
    );
  }
  const upcoming = status(to, offers) === "upcoming" ? ", upcoming" : "";
  const label = `${name}: ${periodTitle(to)}${upcoming}`;
  return (
    <Link
      to={`/rewind/${to.address}`}
      aria-label={label}
      title={label}
      className={`${STEP} hover:bg-surface-2`}
    >
      {children}
    </Link>
  );
}

function Stepper({ period, offers }: { period: Period; offers: Offer[] }) {
  return (
    <nav aria-label="Previous and next period" className="flex gap-1.5">
      <Step name="Previous" to={step(period, -1, offers)} offers={offers}>
        <ChevronLeftIcon />
      </Step>
      <Step name="Next" to={step(period, 1, offers)} offers={offers}>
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
          {until && `Preview up to ${formatDay(until)}, final on 1 January`}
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
