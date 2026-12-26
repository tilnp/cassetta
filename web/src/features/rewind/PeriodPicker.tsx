import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { Link } from "react-router";

import { ChevronDownIcon } from "../../components/icons";
import { heard, parsePeriod, periodTitle, status, step, upcomingDay } from "./periods";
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
  const notes = [periodTitle(period)];
  let look = "text-fg font-medium border-transparent hover:bg-surface-2";
  if (state === "upcoming") {
    notes.push("upcoming", `opens on ${upcomingDay(offer.upcoming)}`);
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

// Years are every year the viewer may open, the upcoming one last.
function Years({ period, offer }: { period: Period; offer: Offer }) {
  const years: Period[] = [];
  for (let y = parsePeriod(offer.from); y; y = step(y, 1, [offer])) years.push(y);
  return (
    <div data-columns={4} className="grid grid-cols-4 gap-1">
      {years.map((y) => (
        <Entry key={y.address} period={y} offer={offer} current={y.address === period.address}>
          {y.address}
        </Entry>
      ))}
    </div>
  );
}

// move is where a key leads from the i-th of n entries in rows of columns; null for another key.
function move(key: string, i: number, n: number, columns: number): number | null {
  const to = {
    ArrowLeft: i - 1,
    ArrowRight: i + 1,
    ArrowUp: i - columns,
    ArrowDown: i + columns,
    Home: 0,
    End: n - 1,
  }[key];
  if (to === undefined) return null;
  return to >= 0 && to < n ? to : i;
}

function onArrow(e: KeyboardEvent<HTMLElement>) {
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  const grid = (e.target as HTMLElement).closest<HTMLElement>("[data-columns]");
  if (!grid) return;
  const entries = [...grid.querySelectorAll<HTMLElement>("[role=link], a")];
  const at = entries.indexOf(e.target as HTMLElement);
  const to = at < 0 ? null : move(e.key, at, entries.length, Number(grid.dataset["columns"]));
  if (to === null) return;
  e.preventDefault();
  entries[to]?.focus();
}

const CHOOSE = { year: "Choose a year", month: "Choose a month", week: "Choose a week" };

// PeriodPicker is the page's heading, the period's title, and for a year, a month or a week the button that opens a panel to
// choose another one (docs/design.md, Rewind). The panel takes the focus and gives it back; Esc, a click elsewhere and leaving it
// close it.
export function PeriodPicker({ period, offers }: { period: Period; offers: Offer[] | undefined }) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const id = useId();
  const offer = offers?.find((o) => o.kind === period.kind);
  const title = periodTitle(period);

  useEffect(() => {
    if (!open) return;
    const start = (selector: string) => panel.current?.querySelector<HTMLElement>(selector);
    (start("a[aria-current]") ?? start("a"))?.focus();
    const outside = (e: Event) => {
      const at = e.target as Node;
      if (!panel.current?.contains(at) && !button.current?.contains(at)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", outside);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", outside);
    };
  }, [open]);

  function close() {
    setOpen(false);
    button.current?.focus();
  }

  const heading = "text-2xl leading-8 font-bold tracking-tight md:text-4xl md:leading-10";
  if (period.kind === "all-time" || !offer) return <h1 className={heading}>{title}</h1>;
  return (
    <>
      <h1 className={heading}>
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
          className="hover:bg-surface-2 -mx-1.5 flex cursor-pointer items-center gap-1.5 rounded-md px-1.5"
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
          className="border-border bg-surface shadow-float absolute inset-x-4 top-full z-30 max-h-[calc(100dvh-15rem)] overflow-y-auto rounded-lg border p-3 md:inset-x-auto md:left-0 md:w-96"
        >
          <Years period={period} offer={offer} />
        </div>
      )}
    </>
  );
}
