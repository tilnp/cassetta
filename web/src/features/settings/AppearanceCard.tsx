import { useId } from "react";

import { Card } from "../../components/ui";
import { chooseHere, useThemesHere } from "../../theme/page";
import { ThemeList } from "./ThemeList";

// AppearanceCard is the viewer's own theme (docs/design.md, Settings; ADR-0035): kept in this browser, for guests too.
export function AppearanceCard() {
  const { choice, own, kept } = useThemesHere();
  const name = useId();
  const labelId = `${name}-label`;
  return (
    <Card title="Appearance" headingId="settings-appearance" id="appearance">
      <p id={labelId} className="mb-2 text-sm font-medium">
        Theme
      </p>
      <ThemeList name={name} labelId={labelId} chosen={choice} own={own} onChoose={chooseHere} />
      <p className="text-muted mt-3 text-sm">
        {kept
          ? "Your choice and your own themes are kept in this browser only."
          : "This browser keeps nothing for this site, so your choice and your own themes last until you leave the page."}
      </p>
    </Card>
  );
}
