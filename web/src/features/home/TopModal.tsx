import { useEffect, useId, useRef, type ReactNode } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { CloseIcon } from "../../components/icons";
import { QueryView } from "../../components/ViewState";
import { timeframeLabel, type Timeframe } from "../../timeframes";
import {
  CHART_TITLES,
  LeadSkeleton,
  LeadTile,
  RankedRow,
  RowSkeleton,
  TOP,
  useChart,
  type ChartKind,
  type Row,
} from "./TopList";

const KINDS: readonly ChartKind[] = ["artists", "albums", "tracks"];

function isChartKind(s: string | null): s is ChartKind {
  return KINDS.some((k) => k === s);
}

// COLUMNS are the dialog's three columns of ranks (docs/design.md, "Show more"): 1–5, 6–15, 16–25.
const COLUMNS = [
  [0, 5],
  [5, 15],
  [15, 25],
] as const;

// Every list's #1 is the lead tile here, the tracks' too (on the overview the tracks' #1 is a row like the others),
// its square as wide as the column. From 1024 px the columns sit side by side, three equal thirds, and the rows take
// the height that ends them level (index.css sets --row from the body's width, a container); below, one scrollable
// column in rank order.
const BODY = "grid grid-cols-[minmax(0,1fr)] gap-x-6 lg:grid-cols-3";
const COLUMN = "flex flex-col";

function Column({ start, children }: { start: number; children: ReactNode }) {
  return (
    <ol start={start} className={COLUMN}>
      {children}
    </ol>
  );
}

function Columns({ rows, updatedAt }: { rows: Row[]; updatedAt: number }) {
  return (
    <div data-top-columns className={BODY}>
      {COLUMNS.map(([from, to]) => {
        const part = rows.slice(from, to);
        if (part.length === 0) return null;
        return (
          <Column key={from} start={from + 1}>
            {part.map((row, i) =>
              from === 0 && i === 0 ? (
                <LeadTile key={row.id} row={row} updatedAt={updatedAt} />
              ) : (
                <RankedRow
                  key={row.id}
                  row={row}
                  updatedAt={updatedAt}
                  continues={from > 0 && i === 0}
                />
              ),
            )}
          </Column>
        );
      })}
    </div>
  );
}

function ColumnsSkeleton() {
  return (
    <div data-top-columns className={BODY}>
      {COLUMNS.map(([from, to]) => (
        <Column key={from} start={from + 1}>
          {from === 0 && <LeadSkeleton />}
          {Array.from({ length: to - from - (from === 0 ? 1 : 0) }, (_, i) => (
            <RowSkeleton key={i} continues={from > 0 && i === 0} />
          ))}
        </Column>
      ))}
    </div>
  );
}

// TopDialog is the large modal (docs/design.md, Modals): a native dialog opened with showModal (focus trap, inert
// page), the header with the list's title, its timeframe and the close button, the body scrolling. Esc, the close
// button and a click on the scrim close it; focus starts on the close button and returns to the list's Show more.
function TopDialog({
  kind,
  timeframe,
  onClose,
}: {
  kind: ChartKind;
  timeframe: Timeframe;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const id = useId();
  const chart = useChart(kind, timeframe, TOP, 0);
  const title = CHART_TITLES[kind];

  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    closeButton.current?.focus();
    return () => {
      dialog?.close();
      document.querySelector<HTMLButtonElement>(`[data-show-more="${kind}"]`)?.focus();
    };
  }, [kind]);

  // Esc (the dialog's cancel) and a click on the scrim close it through the address. The content fills the dialog,
  // so a click on the dialog itself is on the scrim; so must its press be: a drag from the content to the scrim
  // (selecting a name) ends in a click on the dialog too. The second click of a double click on Show more
  // (detail 2) lands on the scrim of the dialog the first one opened, and closes nothing.
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    const cancel = (e: Event) => {
      e.preventDefault();
      onClose();
    };
    let pressed: EventTarget | null = null;
    const press = (e: MouseEvent) => {
      pressed = e.target;
    };
    const click = (e: MouseEvent) => {
      if (e.target === dialog && pressed === dialog && e.detail < 2) onClose();
    };
    dialog.addEventListener("cancel", cancel);
    dialog.addEventListener("mousedown", press);
    dialog.addEventListener("click", click);
    return () => {
      dialog.removeEventListener("cancel", cancel);
      dialog.removeEventListener("mousedown", press);
      dialog.removeEventListener("click", click);
    };
  }, [onClose]);

  return (
    // From 1024 px the dialog is as wide as its columns (--top-width, index.css: each 0.2832 × the overview's content,
    // less where the window's height asks), never wider than the window less 4 rem; at 768–1023 px the
    // large modal with one column; full screen on a phone.
    <dialog
      ref={ref}
      data-top-dialog
      aria-labelledby={`${id}-title`}
      className="bg-surface text-fg shadow-float m-0 h-full max-h-none w-full max-w-none p-0 open:flex md:m-auto md:h-fit md:max-h-[calc(100dvh-4rem)] md:w-[calc(100%-4rem)] md:max-w-300 md:rounded-xl lg:w-(--top-width) lg:max-w-[calc(100%-4rem)]"
    >
      <div className="flex min-h-0 w-full flex-col">
        {/* From 1024 px a fixed height (--top-head, index.css), which the dialog's width counts on; below, as tall as
            its padding and the close button (phones unchanged). */}
        <div className="border-border flex shrink-0 items-center justify-between gap-3 border-b px-5 py-3 lg:h-(--top-head) lg:py-0">
          <h2 id={`${id}-title`} className="text-[0.9375rem] leading-5 font-semibold">
            {title} <span className="text-muted font-normal">{timeframeLabel(timeframe)}</span>
          </h2>
          <button
            ref={closeButton}
            type="button"
            aria-label="Close"
            title="Close"
            onClick={onClose}
            className="text-muted hover:bg-surface-2 hover:text-fg -mr-2 grid size-8 place-items-center rounded-md pointer-coarse:size-10"
          >
            <CloseIcon />
          </button>
        </div>
        <div className="@container min-h-0 flex-1 overflow-y-auto p-5">
          <QueryView
            query={chart}
            label={`the ${title.toLowerCase()}`}
            skeleton={<ColumnsSkeleton />}
            isEmpty={(p) => p.total === 0}
            empty={
              <p className="text-muted py-6 text-center text-sm">No plays in this timeframe.</p>
            }
          >
            {(page) => <Columns rows={page.rows} updatedAt={chart.dataUpdatedAt} />}
          </QueryView>
        </div>
      </div>
    </dialog>
  );
}

// TopModal is the top 25 of the list in the address (`?top=artists`, docs/design.md "Show more"): back closes it, a
// reload or a shared link opens it. Closing goes back when the page opened it, else removes the parameter in place;
// a list the viewer may not open (capped below 25, or not a list) is removed from the address.
export function TopModal({
  viewer,
  timeframe,
}: {
  viewer: Schemas["Viewer"];
  timeframe: Timeframe;
}) {
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const top = params.get("top");
  const kind = isChartKind(top) && viewer.topListLimit >= TOP ? top : null;

  const remove = () => {
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        next.delete("top");
        return next;
      },
      { replace: true },
    );
  };

  const refused = top !== null && kind === null;
  useEffect(() => {
    if (refused) remove();
  });

  if (!kind) return null;
  const openedHere = (location.state as { top?: string } | null)?.top === kind;
  return (
    <TopDialog
      key={kind}
      kind={kind}
      timeframe={timeframe}
      onClose={() => {
        if (openedHere) void navigate(-1);
        else remove();
      }}
    />
  );
}
