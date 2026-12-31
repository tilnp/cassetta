import type { ReactNode } from "react";
import { useHref, useLinkClickHandler, useNavigate } from "react-router";

import { ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { Segments, SegmentsSkeleton } from "../../components/Segments";
import { useShortcut } from "../../shortcuts/actions";
import type { ShortcutId } from "../../shortcuts/registry";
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
  const open = KINDS.flatMap(([kind]) => offers.filter((o) => o.kind === kind));
  const at = open.findIndex((o) => o.kind === period.kind);
  // The kind beside this one of those the viewer has, at the matching period, as its link leads to it; undefined: this is the only one.
  const beside = (by: -1 | 1) => {
    if (at < 0 || open.length < 2) return undefined;
    const offer = open[at + by];
    return offer ? switchKind(period, offer) : null;
  };
  useSteps("rewind.longer", beside(1), offers);
  useSteps("rewind.shorter", beside(-1), offers);
  const items = KINDS.flatMap(([kind, label]) => {
    const offer = offers.find((o) => o.kind === kind);
    if (!offer) return [];
    const current = kind === period.kind;
    const to = current ? period : switchKind(period, offer);
    return [{ key: kind, to: `/rewind/${to.address}`, label, title: periodTitle(to), current }];
  });
  return <Segments label="Kind of period" items={items} />;
}

// title names a period, and says when it is the one that opens next.
function title(to: Period, offers: Offer[]): string {
  return periodTitle(to) + (status(to, offers) === "upcoming" ? ", upcoming" : "");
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
  const label = to ? `${name}: ${title(to, offers)}` : name;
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

// useSteps gives a shortcut the period it leads to; null: there is none in that direction; undefined: the page doesn't have the shortcut.
function useSteps(id: ShortcutId, to: Period | null | undefined, offers: Offer[]) {
  const navigate = useNavigate();
  useShortcut(
    id,
    to &&
      (() => {
        void navigate(`/rewind/${to.address}`);
        return title(to, offers);
      }),
  );
}

function Stepper({ period, offers }: { period: Period; offers: Offer[] }) {
  const previous = step(period, -1, offers);
  const next = step(period, 1, offers);
  useSteps("rewind.previous", previous, offers);
  useSteps("rewind.next", next, offers);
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
