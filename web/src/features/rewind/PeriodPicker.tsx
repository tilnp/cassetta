import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { Link } from "react-router";

import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon } from "../../components/icons";
import { MONTHS } from "../../timeframes";
import {
  heard,
  parsePeriod,
  periodOf,
  periodRange,
  periodTitle,
  status,
  step,
  dayAndMonth,
  weeksByMonth,
} from "./periods";
import type { Offer, Period } from "./periods";

const CELL =
  "flex min-h-9 flex-col items-center justify-center rounded-md border px-1 text-[0.8125rem] leading-4 whitespace-nowrap pointer-coarse:min-h-10";

// Entry is a period in the picker: a link, dimmed without listens, dashed while it is upcoming; one the viewer may not open keeps
// its place as a disabled link.
function Entry({
  period,
  current,
  offer,
  children,
}: {
  period: Period;
  current: boolean;
  offer: Offer;
  children: ReactNode;
}) {
  const state = status(period, [offer]);
  if (state === "closed") {
    return (
      <span role="link" aria-disabled="true" className={`${CELL} text-muted/50 border-transparent`}>
        {children}
      </span>
    );
  }
  const days = periodRange(period);
  const notes = [periodTitle(period), ...(days ? [days] : [])];
  let look = "text-fg font-medium border-transparent hover:bg-surface-2";
  if (state === "upcoming") {
    notes.push("upcoming", `opens on ${dayAndMonth(offer.upcoming?.availableOn ?? "")}`);
    look = "text-muted border-control-border border-dashed hover:bg-surface-2";
  } else if (offer.preview && period.address === offer.to) notes.push("preview");
  if (state === "open" && !heard(period.address, offer)) {
    notes.push("no listens");
    look = "text-muted border-transparent hover:bg-surface-2";
  }
  return (
    <Link
      to={`/rewind/${period.address}`}
      aria-label={notes.join(", ")}
      title={notes.join(", ")}
      aria-current={current ? "true" : undefined}
      className={`${CELL} ${current ? "bg-accent-soft text-accent border-transparent font-medium" : look}`}
    >
      {children}
    </Link>
  );
}

// Entries are the panel's periods in rows, each row under its label if it has one.
function Entries({
  rows,
  columns,
  period,
  offer,
  text,
}: {
  rows: { label?: string; periods: Period[] }[];
  columns: string;
  period: Period;
  offer: Offer;
  text: (p: Period) => string;
}) {
  return (
    <div data-entries className="flex flex-col gap-1">
      {rows.map(({ label, periods }) => (
        <div key={label ?? periods[0]?.address} data-row className={`grid gap-1 ${columns}`}>
          {label && (
            <span aria-hidden="true" className="text-muted self-center text-xs">
              {label}
            </span>
          )}
          {periods.map((p) => (
            <Entry key={p.address} period={p} offer={offer} current={p.address === period.address}>
              {text(p)}
            </Entry>
          ))}
        </div>
      ))}
    </div>
  );
}

function inRows(periods: Period[], columns: number): { periods: Period[] }[] {
  const rows = [];
  for (let i = 0; i < periods.length; i += columns)
    rows.push({ periods: periods.slice(i, i + columns) });
  return rows;
}

// Years are every year the viewer may open, the upcoming one last.
function Years({ period, offer }: { period: Period; offer: Offer }) {
  const years: Period[] = [];
  for (let y = parsePeriod(offer.from); y; y = step(y, 1, [offer])) years.push(y);
  return (
    <Entries
      rows={inRows(years, 4)}
      columns="grid-cols-4"
      period={period}
      offer={offer}
      text={(y) => y.address}
    />
  );
}

const TURN =
  "border-control-border text-fg hover:bg-surface-2 grid size-9 place-items-center rounded-md border aria-disabled:cursor-not-allowed aria-disabled:opacity-40 aria-disabled:hover:bg-transparent pointer-coarse:size-10";

// OfYear shows one year's periods, the open one's year first, and turns to the others the viewer may open. At an end a button is
// only marked as disabled: really disabled it would lose the focus it has when it led there.
function OfYear({
  period,
  offer,
  children,
}: {
  period: Period;
  offer: Offer;
  children: (year: string) => ReactNode;
}) {
  const first = Number(offer.from.slice(0, 4));
  const last = Number((offer.upcoming?.address ?? offer.to).slice(0, 4));
  const [year, setYear] = useState(
    Math.min(Math.max(Number(period.address.slice(0, 4)), first), last),
  );
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <button
          type="button"
          aria-label="Previous year"
          aria-disabled={year <= first}
          onClick={() => {
            setYear(Math.max(year - 1, first));
          }}
          className={TURN}
        >
          <ChevronLeftIcon />
        </button>
        <select
          aria-label="Year"
          value={year}
          onChange={(e) => {
            setYear(Number(e.target.value));
          }}
          className="border-control-border bg-surface text-fg min-h-10 rounded-md border px-3 py-1.5 text-base font-medium md:min-h-9 md:text-sm"
        >
          {Array.from({ length: last - first + 1 }, (_, i) => (
            <option key={i}>{first + i}</option>
          ))}
        </select>
        <button
          type="button"
          aria-label="Next year"
          aria-disabled={year >= last}
          onClick={() => {
            setYear(Math.min(year + 1, last));
          }}
          className={TURN}
        >
          <ChevronRightIcon />
        </button>
      </div>
      {children(String(year).padStart(4, "0"))}
    </div>
  );
}

// Months are a year's twelve, four in a row.
function Months({ period, offer }: { period: Period; offer: Offer }) {
  return (
    <OfYear period={period} offer={offer}>
      {(year) => (
        <Entries
          rows={inRows(
            MONTHS.map((_, i) => periodOf("month", `${year}-${String(i + 1).padStart(2, "0")}-01`)),
            4,
          )}
          columns="grid-cols-4"
          period={period}
          offer={offer}
          text={(m) => periodTitle(m).slice(0, 3)}
        />
      )}
    </OfYear>
  );
}

// Weeks are a year's, a row for each month, each as its days ("31–6").
function Weeks({ period, offer }: { period: Period; offer: Offer }) {
  const day = (d: string | null) => String(Number(d?.slice(8)));
  return (
    <OfYear period={period} offer={offer}>
      {(year) => (
        <Entries
          rows={weeksByMonth(year).map((periods, i) => ({
            label: (MONTHS[i] ?? "").slice(0, 3),
            periods,
          }))}
          columns="grid-cols-[1.75rem_repeat(5,minmax(0,1fr))]"
          period={period}
          offer={offer}
          text={(w) => `${day(w.first)}–${day(w.last)}`}
        />
      )}
    </OfYear>
  );
}

// focusOn is where a key leads from an entry: left and right to the one beside it, up and down to the same place in the row above
// or below (its last one in a shorter row); null for another key.
function focusOn(key: string, entry: HTMLElement): HTMLElement | null | undefined {
  const all = entry.closest("[data-entries]")?.querySelectorAll<HTMLElement>("[role=link], a");
  const row = entry.closest("[data-row]");
  if (!all || !row) return null;
  const at = [...all].indexOf(entry);
  const inRow = (r: Element | null) => {
    const there = r?.querySelectorAll<HTMLElement>("[role=link], a");
    const column = [...row.querySelectorAll("[role=link], a")].indexOf(entry);
    return there?.[Math.min(column, there.length - 1)];
  };
  switch (key) {
    case "ArrowLeft":
      return all[at - 1];
    case "ArrowRight":
      return all[at + 1];
    case "ArrowUp":
      return inRow(row.previousElementSibling);
    case "ArrowDown":
      return inRow(row.nextElementSibling);
    case "Home":
      return [...all].find((e) => e.matches("a"));
    case "End":
      return [...all].findLast((e) => e.matches("a"));
    default:
      return null;
  }
}

function onArrow(e: KeyboardEvent<HTMLElement>) {
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  const to = focusOn(e.key, e.target as HTMLElement);
  if (to === null) return;
  e.preventDefault();
  to?.focus(); // nothing past an end; a period that can't be opened takes no focus
}

const CHOOSE = { year: "Choose a year", month: "Choose a month", week: "Choose a week" };

// PeriodPicker is the page's heading, the period's title, and for a year, a month or a week the button that opens a panel to
// choose another one (docs/design.md, Rewind). The panel takes the focus and gives it back; Esc, a click elsewhere and leaving it
// close it. The heading and the panel can have the focus themselves (tabIndex -1): a press on something in them that can't, in
// Safari a link or a button too, would give it to the page's <main>, which is leaving them.
export function PeriodPicker({ period, offers }: { period: Period; offers: Offer[] | undefined }) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const top = useRef<HTMLHeadingElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const id = useId();
  const offer = offers?.find((o) => o.kind === period.kind);
  const title = periodTitle(period);
  // Another period, by the browser's Back or Forward too, closes it (set while rendering, React's "adjusting state" pattern).
  const [seen, setSeen] = useState(period.address);
  if (seen !== period.address) {
    setSeen(period.address);
    setOpen(false);
  }

  useEffect(() => {
    if (!open) return;
    const title = button.current;
    const start = (selector: string) => panel.current?.querySelector<HTMLElement>(selector);
    (start("a[aria-current]") ?? start("a"))?.focus();
    const outside = (e: Event) => {
      const at = e.target as Node;
      if (!panel.current?.contains(at) && !top.current?.contains(at)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", outside);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", outside);
      // Closed with the focus in it, by Back say: it went with the panel. The page stays where it is.
      if (document.activeElement === document.body) title?.focus({ preventScroll: true });
    };
  }, [open]);

  function close() {
    setOpen(false);
    button.current?.focus();
  }

  // The narrowest phones get a smaller title: "September 2023" beside the steps takes one line.
  const heading =
    "text-lg leading-8 font-bold tracking-tight min-[22rem]:text-2xl md:text-4xl md:leading-10";
  if (period.kind === "all-time" || !offer) return <h1 className={heading}>{title}</h1>;
  return (
    <>
      <h1 ref={top} tabIndex={-1} className={`w-fit ${heading}`}>
        <button
          ref={button}
          type="button"
          title={CHOOSE[period.kind]}
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-controls={open ? id : undefined}
          onClick={() => {
            setOpen(!open);
          }}
          className="hover:bg-surface-2 -mx-1.5 flex cursor-pointer items-center gap-1.5 rounded-md px-1.5 text-left"
        >
          {title}
          <ChevronDownIcon className="text-muted" />
        </button>
      </h1>
      {open && (
        // The keys and the click are those of the links inside: the arrows move among them, choosing one closes the panel.
        // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
        <div
          ref={panel}
          id={id}
          role="dialog"
          tabIndex={-1}
          aria-label={CHOOSE[period.kind]}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              close();
            } else onArrow(e);
          }}
          onClick={(e) => {
            if ((e.target as HTMLElement).closest("a")) close();
          }}
          className="border-border bg-surface shadow-float absolute inset-x-4 top-full z-30 max-h-[calc(100dvh-15rem)] overflow-y-auto rounded-lg border p-3 md:max-h-[calc(100dvh-8rem)] md:inset-x-auto md:left-0 md:w-96"
        >
          {period.kind === "year" && <Years period={period} offer={offer} />}
          {period.kind === "month" && <Months period={period} offer={offer} />}
          {period.kind === "week" && <Weeks period={period} offer={offer} />}
        </div>
      )}
    </>
  );
}
