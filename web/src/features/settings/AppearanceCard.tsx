import { useId, useState } from "react";

import { Card } from "../../components/ui";
import { applyLook } from "../../theme/apply";
import { AUTOMATIC, DEFAULT_DARK, DEFAULT_LIGHT } from "../../theme/builtin";
import { readChoice, storeChoice } from "../../theme/stored";

const choices: [string, string][] = [
  [AUTOMATIC, "System"],
  [DEFAULT_LIGHT.id, "Light"],
  [DEFAULT_DARK.id, "Dark"],
];

// AppearanceCard is the viewer's own display preference (docs/design.md): kept in this browser, for guests too.
export function AppearanceCard() {
  const [scheme, setScheme] = useState(() => readChoice());
  const name = useId();
  const labelId = `${name}-label`;
  return (
    <Card title="Appearance" headingId="settings-appearance" id="appearance">
      <p id={labelId} className="mb-2 text-sm font-medium">
        Theme
      </p>
      <div role="radiogroup" aria-labelledby={labelId} className="flex flex-wrap gap-4">
        {choices.map(([value, label]) => (
          <label key={value} className="flex items-center gap-2 text-sm">
            <input
              type="radio"
              name={name}
              value={value}
              checked={scheme === value}
              className="accent-accent size-4"
              onChange={() => {
                setScheme(value);
                storeChoice(value);
                applyLook(value);
              }}
            />
            {label}
          </label>
        ))}
      </div>
      <p className="text-muted mt-3 text-sm">Kept in this browser only.</p>
    </Card>
  );
}
