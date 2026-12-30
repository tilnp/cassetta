import { type ReactNode } from "react";

import {
  AUTOMATIC,
  AUTOMATIC_NAME,
  BUILT_IN,
  DEFAULT_DARK,
  DEFAULT_LIGHT,
} from "../../theme/builtin";
import type { Colors } from "../../theme/colors";
import type { OwnTheme } from "../../theme/own";

// Swatch is a theme in small: a card on its background with a line of text and one of its accent. Decorative, since the name is beside it.
function Swatch({ colors }: { colors: Colors }) {
  return (
    <span className="flex flex-1 items-center p-1.5" style={{ background: colors.background }}>
      <span
        className="flex h-full flex-1 flex-col justify-center gap-1 rounded-sm border px-1"
        style={{ background: colors.surface, borderColor: colors.border }}
      >
        <span className="h-1 w-full rounded-full" style={{ background: colors.text }} />
        <span className="h-1 w-2/3 rounded-full" style={{ background: colors.accent }} />
      </span>
    </span>
  );
}

// ThemeOption is one theme of the group called name: a native radio, so the arrow keys go through all of them.
export function ThemeOption({
  name,
  id,
  label,
  swatches,
  checked,
  disabled,
  onChoose,
}: {
  name: string;
  id: string;
  label: string;
  swatches: readonly Colors[];
  checked: boolean;
  disabled?: boolean | undefined;
  onChoose: (id: string) => void;
}) {
  return (
    <label className="border-border has-checked:border-accent hover:bg-surface-2 flex min-h-14 min-w-0 flex-1 items-center gap-3 rounded-md border px-3 py-2 text-sm">
      <input
        type="radio"
        name={name}
        value={id}
        checked={checked}
        disabled={disabled}
        className="accent-accent size-4 shrink-0"
        onChange={() => {
          onChoose(id);
        }}
      />
      <span
        aria-hidden="true"
        className="border-control-border flex h-10 w-16 shrink-0 overflow-hidden rounded-sm border"
      >
        {swatches.map((colors, i) => (
          <Swatch key={i} colors={colors} />
        ))}
      </span>
      <span className="min-w-0 wrap-anywhere">{label}</span>
    </label>
  );
}

const LISTED: readonly { id: string; name: string; swatches: readonly Colors[] }[] = [
  { id: AUTOMATIC, name: AUTOMATIC_NAME, swatches: [DEFAULT_LIGHT.colors, DEFAULT_DARK.colors] },
  ...BUILT_IN.map(({ id, name, colors }) => ({ id, name, swatches: [colors] })),
];

// ThemeList is every theme there is to choose, the built-in ones and one's own, as one group of radios (docs/design.md, Settings). chosen is undefined while it
// isn't known yet.
export function ThemeList({
  name,
  labelId,
  chosen,
  own,
  disabled,
  onChoose,
  actions,
}: {
  name: string;
  labelId: string;
  chosen: string | undefined;
  own: readonly OwnTheme[];
  disabled?: boolean;
  onChoose: (id: string) => void;
  actions?: (theme: OwnTheme) => ReactNode;
}) {
  const option = { name, disabled, onChoose };
  return (
    <div role="radiogroup" aria-labelledby={labelId} className="grid gap-2 sm:grid-cols-2">
      {LISTED.map((t) => (
        <ThemeOption
          key={t.id}
          {...option}
          id={t.id}
          label={t.name}
          swatches={t.swatches}
          checked={t.id === chosen}
        />
      ))}
      {own.map((t) => (
        <div
          key={t.id}
          className="flex min-w-0 flex-col gap-2 sm:col-span-2 sm:flex-row sm:items-center"
        >
          <ThemeOption
            {...option}
            id={t.id}
            label={t.name}
            swatches={[t.colors]}
            checked={t.id === chosen}
          />
          {actions?.(t)}
        </div>
      ))}
    </div>
  );
}
