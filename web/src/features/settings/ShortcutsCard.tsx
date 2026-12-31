import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocation } from "react-router";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useAdminShortcuts, useSwitchingTo, useSwitchShortcuts } from "../../api/shortcuts";
import { CheckboxField, FormMessage } from "../../components/form";
import { Card } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import { switchHere, useShortcutsHere } from "../../shortcuts/here";
import { SWITCH } from "../../shortcuts/ShortcutsDialog";

// ShortcutsCard switches the viewer's keyboard shortcuts on or off (docs/design.md, Settings; ADR-0036): the admin's on the server, a guest's in their browser.
export function ShortcutsCard() {
  return useIsAdmin() ? <AdminSwitch /> : <GuestSwitch />;
}

function AdminSwitch() {
  const shortcuts = useAdminShortcuts();
  return (
    <QueryView
      query={shortcuts}
      label="whether your keyboard shortcuts are on"
      skeleton={<AdminCard />}
    >
      {(stored) => <AdminCard stored={stored} />}
    </QueryView>
  );
}

function AdminCard({ stored }: { stored?: Schemas["KeyboardShortcuts"] }) {
  const change = useSwitchShortcuts();
  const switching = useSwitchingTo();
  const [picked, setPicked] = useState<boolean>(); // the mutation says that it runs a moment after the click
  return (
    <Switch
      on={picked ?? switching ?? stored?.enabled ?? true}
      disabled={!stored}
      onSwitch={(on) => {
        setPicked(on);
        change.mutate(on, {
          onSettled: () => {
            setPicked(undefined);
          },
        });
      }}
      note="This is for you, on every device you sign in on. Guests choose for themselves."
    >
      {change.isError && <FormMessage>{genericFailure(change.error, true)}</FormMessage>}
    </Switch>
  );
}

function GuestSwitch() {
  const { on, kept } = useShortcutsHere();
  return (
    <Switch
      on={on}
      onSwitch={switchHere}
      note={
        kept
          ? "This is kept in this browser only."
          : "This browser keeps nothing for this site, so this lasts until you leave the page."
      }
    />
  );
}

// The visit that the list's link last led to the switch. Not in the component: the card can come back at the same address, after a restore for example.
let led: string | undefined;

function Switch({
  on,
  disabled = false,
  onSwitch,
  note,
  children,
}: {
  on: boolean;
  disabled?: boolean;
  onSwitch: (on: boolean) => void;
  note: string;
  children?: ReactNode;
}) {
  // The list of the shortcuts links here: the switch then gets the focus, once for each time it is followed.
  const { hash, key } = useLocation();
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (disabled || hash !== SWITCH.hash || led === key) return;
    led = key;
    box.current?.focus();
  }, [disabled, hash, key]);
  return (
    <Card
      title="Keyboard shortcuts"
      headingId="settings-keyboard-shortcuts"
      geometry="settings-keyboard-shortcuts"
      id={SWITCH.hash.slice(1)}
    >
      <div className="flex flex-col gap-3">
        <CheckboxField
          ref={box}
          label="Keyboard shortcuts"
          hint="Press ? on any page to see them all. Esc, Enter, Tab and the arrow keys inside a control work either way."
          checked={on}
          disabled={disabled}
          onChange={(e) => {
            onSwitch(e.target.checked);
          }}
        />
        {children}
        <p className="text-muted text-sm">{note}</p>
      </div>
    </Card>
  );
}
