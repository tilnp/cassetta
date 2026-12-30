import { useId, useState, type ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useChooseTheme, useThemes } from "../../api/themes";
import { FormMessage } from "../../components/form";
import { Card } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import type { OwnTheme } from "../../theme/own";
import { chooseHere, useThemesHere } from "../../theme/page";
import { ThemeList } from "./ThemeList";

// AppearanceCard is the viewer's theme (docs/design.md, Settings; ADR-0035): the admin's is on the server and follows them to every device, a guest's is their
// browser's.
export function AppearanceCard() {
  return useIsAdmin() ? <AdminThemes /> : <GuestThemes />;
}

function AdminThemes() {
  const themes = useThemes();
  return (
    <QueryView query={themes} label="your themes" skeleton={<AdminList />}>
      {(stored) => <AdminList themes={stored} />}
    </QueryView>
  );
}

function AdminList({ themes }: { themes?: Schemas["Themes"] }) {
  const here = useThemesHere();
  const choose = useChooseTheme();
  const [picked, setPicked] = useState<string>(); // until it is stored: the mutation says that it runs a moment after the click
  const stored = themes && (themes.active ?? here.choice); // until the first choice, the page has this browser's
  return (
    <Themes
      chosen={picked ?? stored}
      own={themes?.own ?? []}
      disabled={!themes}
      onChoose={(id) => {
        setPicked(id);
        choose.mutate(id, {
          onSettled: () => {
            setPicked(undefined);
          },
        });
      }}
      note="Your choice and your own themes are for you, on every device you sign in on. Guests choose for themselves."
    >
      {choose.isError && <FormMessage>{genericFailure(choose.error, true)}</FormMessage>}
    </Themes>
  );
}

function GuestThemes() {
  const { choice, own, kept } = useThemesHere();
  return (
    <Themes
      chosen={choice}
      own={own}
      onChoose={chooseHere}
      note={
        kept
          ? "Your choice and your own themes are kept in this browser only."
          : "This browser keeps nothing for this site, so your choice and your own themes last until you leave the page."
      }
    />
  );
}

function Themes({
  chosen,
  own,
  disabled = false,
  onChoose,
  note,
  children,
}: {
  chosen: string | undefined;
  own: readonly OwnTheme[];
  disabled?: boolean;
  onChoose: (id: string) => void;
  note: string;
  children?: ReactNode;
}) {
  const name = useId();
  const labelId = `${name}-label`;
  return (
    <Card title="Appearance" headingId="settings-appearance" id="appearance">
      <p id={labelId} className="mb-2 text-sm font-medium">
        Theme
      </p>
      <div className="flex flex-col gap-3">
        <ThemeList
          name={name}
          labelId={labelId}
          chosen={chosen}
          own={own}
          disabled={disabled}
          onChoose={onChoose}
        />
        {children}
        <p className="text-muted text-sm">{note}</p>
      </div>
    </Card>
  );
}
