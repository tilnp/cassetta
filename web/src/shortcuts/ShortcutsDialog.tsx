import { Fragment } from "react";
import { Link } from "react-router";

import { useShortcutsOn } from "../api/shortcuts";
import { useViewer } from "../api/viewer";
import { FormDialog } from "../components/Dialog";
import { ALWAYS, PLACES, shortcutsOf, type Shortcut } from "./registry";

// Where the switch is; the page there puts the focus on it (features/settings/ShortcutsCard.tsx).
export const SWITCH = { pathname: "/settings/appearance", hash: "#keyboard-shortcuts" };

// What a key has printed on it, and how it is read out.
const KEYS: Record<string, readonly [string, string]> = {
  ArrowLeft: ["←", "Left arrow"],
  ArrowRight: ["→", "Right arrow"],
  ArrowUp: ["↑", "Up arrow"],
  ArrowDown: ["↓", "Down arrow"],
  Escape: ["Esc", "Escape"],
  "?": ["?", "Question mark"],
};

function Key({ name }: { name: string }) {
  const plain = name.length === 1 ? name.toUpperCase() : name;
  const [printed, spoken] = KEYS[name] ?? [plain, plain];
  return (
    <kbd className="border-control-border bg-surface-2 inline-grid h-6 min-w-6 place-items-center rounded-sm border px-1.5 font-sans text-xs font-medium">
      {printed === spoken ? (
        printed
      ) : (
        <>
          <span
            aria-hidden="true"
            className={name.startsWith("Arrow") ? "text-base leading-none" : ""}
          >
            {printed}
          </span>
          <span className="sr-only">{spoken}</span>
        </>
      )}
    </kbd>
  );
}

type Row = Pick<Shortcut, "key" | "shift" | "text">;

function Group({ title, rows }: { title: string; rows: readonly Row[] }) {
  if (rows.length === 0) return null;
  return (
    <section>
      <h3 className="mb-1 text-sm font-semibold">{title}</h3>
      <dl className="divide-border divide-y text-sm">
        {rows.map(({ key, shift, text }) => (
          <div key={text} className="flex items-center justify-between gap-4 py-1">
            <dt>{text}</dt>
            <dd className="flex shrink-0 items-center gap-1">
              {[...(shift ? ["Shift"] : []), key].map((name, i) => (
                <Fragment key={name}>
                  {i > 0 && <span className="text-muted">+</span>}
                  <Key name={name} />
                </Fragment>
              ))}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

const STATE = "border-border bg-surface-2 rounded-md border px-3 py-2 text-sm";

// ShortcutsDialog lists the keyboard shortcuts that this viewer has (docs/design.md, Keyboard shortcuts; ADR-0036), from the registry that the listener reads.
export function ShortcutsDialog({
  onClose,
  returnFocus,
}: {
  onClose: () => void;
  returnFocus: () => void;
}) {
  const on = useShortcutsOn();
  const mine = shortcutsOf(useViewer().data);
  return (
    <FormDialog title="Keyboard shortcuts" onClose={onClose} keep={false} returnFocus={returnFocus}>
      <div className="flex flex-col gap-5">
        {on === false && <p className={STATE}>Keyboard shortcuts are off.</p>}
        {on === undefined && (
          <p className={STATE}>
            They don't work yet: Cassetta still has to find out if you turned them off.
          </p>
        )}
        <p className="text-muted hidden text-sm pointer-coarse:block">
          You need a keyboard for these, for example one connected to your phone or tablet.
        </p>
        {PLACES.map(({ place, title }) => (
          <Group key={place} title={title} rows={mine.filter((s) => s.place === place)} />
        ))}
        <Group title="Always, also when they are off" rows={ALWAYS} />
        <p className="border-border border-t pt-4 text-sm">
          <Link to={SWITCH} className="text-accent underline underline-offset-2">
            Turn keyboard shortcuts on or off
          </Link>
        </p>
      </div>
    </FormDialog>
  );
}
