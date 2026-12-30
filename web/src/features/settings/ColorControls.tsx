import { useId, useState } from "react";

import { TextField } from "../../components/form";
import { DEFAULT_DARK } from "../../theme/builtin";
import { COLOR_NAMES, type ColorName, type Colors } from "../../theme/colors";
import { isHex } from "../../theme/contrast";
import { hexOf, hslOf, type HSL } from "../../theme/hsl";
import { COLOR_LABELS } from "./themeTexts";

// ColorChoice is which of a theme's six colors the controls below it change.
export function ColorChoice({
  colors,
  selected,
  onSelect,
}: {
  colors: Colors;
  selected: ColorName;
  onSelect: (name: ColorName) => void;
}) {
  const group = useId();
  return (
    <div role="radiogroup" aria-label="Color to change" className="grid grid-cols-3 gap-2">
      {COLOR_NAMES.map((name) => (
        <label
          key={name}
          className="border-border has-checked:border-accent has-checked:bg-accent-soft outline-focus relative flex min-h-10 min-w-0 flex-col items-stretch gap-1 rounded-md border p-1.5 text-center text-[0.8125rem] sm:flex-row sm:items-center sm:gap-2 sm:px-2 sm:text-left outline-offset-2 has-focus-visible:outline-2"
        >
          <input
            type="radio"
            name={group}
            value={name}
            checked={name === selected}
            className="absolute inset-0 m-0 size-full opacity-0"
            onChange={() => {
              onSelect(name);
            }}
          />
          <span
            aria-hidden="true"
            className="border-control-border h-4 shrink-0 rounded-sm border sm:size-5"
            style={{ background: colors[name] }}
          />
          <span className="min-w-0 leading-tight wrap-anywhere">{COLOR_LABELS[name].label}</span>
        </label>
      ))}
    </div>
  );
}

const SLIDERS = [
  { key: "h", label: "Hue", max: 360, unit: "°" },
  { key: "s", label: "Saturation", max: 100, unit: " %" },
  { key: "l", label: "Lightness", max: 100, unit: " %" },
] as const;

// scale shows what a slider leads to: the color at places along it. The hues are shown full, since those of a gray all look the same.
const scale = ({ h, s, l }: HSL, key: keyof HSL, max: number) =>
  `linear-gradient(to right, ${[0, 1, 2, 3, 4, 5, 6].map((i) => hexOf({ ...(key === "h" ? { h, s: 100, l: 50 } : { h, s, l }), [key]: (max * i) / 6 })).join(", ")})`;

const CODE_ERROR = `Six digits from 0 to f after a #, such as ${DEFAULT_DARK.colors.accent}.`;

// ColorFields change one color. They are the page's own, not the browser's color picker: that one opens over the sample on a phone.
export function ColorFields({
  name,
  color,
  error,
  onChange,
  onInvalid,
}: {
  name: ColorName;
  color: string;
  error: string | undefined;
  onChange: (hex: string) => void;
  onInvalid: (invalid: boolean) => void;
}) {
  // What the sliders were set to, and what was typed, as long as the color is still that. A gray has no hue of its own, so its slider would jump.
  const [set, setSet] = useState<HSL>();
  const [typed, setTyped] = useState<string>();
  const hsl = set && hexOf(set) === color ? set : hslOf(color);
  const invalid = typed !== undefined && !isHex(hexFrom(typed));
  return (
    <div role="group" aria-label={COLOR_LABELS[name].label} className="flex flex-col gap-3">
      <p className="text-muted text-[0.8125rem]">{COLOR_LABELS[name].use}</p>
      {SLIDERS.map(({ key, label, max, unit }) => (
        <label key={key} className="grid grid-cols-[5rem_1fr_3rem] items-center gap-x-2 text-sm">
          <span>{label}</span>
          <span className="flex min-w-0 flex-col gap-1">
            <input
              type="range"
              min={0}
              max={max}
              value={Math.round(hsl[key])}
              aria-valuetext={`${String(Math.round(hsl[key]))}${unit}`}
              className="accent-accent h-6 w-full min-w-0"
              onChange={(e) => {
                const next = { ...hsl, [key]: Number(e.target.value) };
                setSet(next);
                setTyped(undefined);
                onInvalid(false);
                onChange(hexOf(next));
              }}
            />
            <span
              aria-hidden="true"
              className="h-1.5 rounded-full"
              style={{ background: scale(hsl, key, max) }}
            />
          </span>
          <span aria-hidden="true" className="text-muted text-right text-[0.8125rem]">
            {Math.round(hsl[key])}
            {unit}
          </span>
        </label>
      ))}
      <TextField
        label="Hex code"
        name="hex"
        value={typed ?? color}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        error={invalid ? CODE_ERROR : error}
        onChange={(e) => {
          const hex = hexFrom(e.target.value);
          setTyped(e.target.value);
          onInvalid(!isHex(hex));
          if (isHex(hex)) onChange(hex);
        }}
        onBlur={() => {
          if (!invalid) setTyped(undefined);
        }}
      />
    </div>
  );
}

// hexFrom is what was typed as a color is written: in lower case, with its #.
function hexFrom(typed: string): string {
  const v = typed.trim().toLowerCase();
  return v.startsWith("#") ? v : `#${v}`;
}
