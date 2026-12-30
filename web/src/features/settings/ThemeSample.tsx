import type { CSSProperties } from "react";

import { calculate, isDark, TOKENS, type Colors } from "../../theme/colors";

const HEAT = ["bg-heat-0", "bg-heat-1", "bg-heat-2", "bg-heat-3", "bg-heat-4"];

// ThemeSample is a small page in a theme's colors, all of them, the calculated ones too. It sets the color tokens for itself alone, so what is around it stays
// as it is. A picture: nothing in it can be used.
export function ThemeSample({ colors }: { colors: Colors }) {
  const tokens = calculate(colors);
  const style: CSSProperties & Record<string, string> = {
    colorScheme: isDark(colors.background) ? "dark" : "light",
  };
  for (const token of TOKENS) style[`--color-${token}`] = tokens[token];
  return (
    <div
      role="img"
      aria-label="Sample of the theme"
      data-theme-sample
      style={style}
      className="bg-bg text-fg border-control-border rounded-md border p-3 text-[0.8125rem] leading-5"
    >
      <div className="border-border bg-surface flex flex-col gap-2 rounded-md border p-3">
        <div className="flex items-center justify-between gap-2">
          <span className="font-semibold">Top artists</span>
          <span className="bg-accent-soft text-accent rounded-sm px-2">365 days</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="min-w-0 truncate">
            Artist <span className="text-muted">128 plays</span>
          </span>
          <span className="flex shrink-0 gap-0.5">
            {HEAT.map((step) => (
              <span key={step} className={`size-3 rounded-[0.125rem] ${step}`} />
            ))}
          </span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-accent underline underline-offset-2">A link</span>
          <span className="flex gap-1.5">
            <span className="border-control-border rounded-md border px-2">Cancel</span>
            <span className="bg-accent text-accent-fg rounded-md px-2 font-semibold">Save</span>
          </span>
        </div>
      </div>
    </div>
  );
}
