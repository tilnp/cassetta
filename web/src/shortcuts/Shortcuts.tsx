import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation } from "react-router";

import { useShortcutsOn } from "../api/shortcuts";
import { actionOf, useShortcut } from "./actions";
import { SHORTCUTS } from "./registry";
import { matches, mayFire } from "./rules";
import { ShortcutsDialog } from "./ShortcutsDialog";

const SAID_MS = 5000; // read out by then; left in the page, it would be found there later, when it is no longer true

// useList opens and closes the list of the shortcuts. It is open at one address: another page, the one with the switch among them, closes it.
function useList() {
  const { key } = useLocation();
  const [at, setAt] = useState<string>();
  if (at !== undefined && at !== key) setAt(undefined);
  const opener = useRef<Element>(null);
  useShortcut("list", () => {
    opener.current = document.activeElement;
    setAt(key);
  });
  const close = useCallback(() => {
    setAt(undefined);
  }, []);
  const returnFocus = useCallback(() => {
    if (opener.current instanceof HTMLElement) opener.current.focus({ preventScroll: true });
  }, []);
  return { open: at === key, close, returnFocus };
}

// Shortcuts is the page's only listener for keyboard shortcuts (ADR-0036), and the line that says what one of them chose, and their list. The layout has it once.
export function Shortcuts() {
  const on = useShortcutsOn();
  const [said, setSaid] = useState("");
  const list = useList();

  useEffect(() => {
    if (!on) return;
    const press = (e: Event) => {
      if (!(e instanceof KeyboardEvent)) return; // a password manager or the autofill can send a "keydown" without a key
      const shortcut = SHORTCUTS.find((s) => matches(s, e) && actionOf(s.id) !== undefined);
      if (!shortcut || !mayFire(e)) return;
      e.preventDefault();
      if (!e.repeat) setSaid(actionOf(shortcut.id)?.() ?? "");
    };
    document.addEventListener("keydown", press);
    return () => {
      document.removeEventListener("keydown", press);
    };
  }, [on]);

  useEffect(() => {
    if (said === "") return;
    const timer = setTimeout(() => {
      setSaid("");
    }, SAID_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [said]);

  return (
    <>
      <p
        aria-live="polite"
        data-shortcuts={on === undefined ? "unknown" : on ? "on" : "off"}
        className="sr-only"
      >
        {said}
      </p>
      {list.open && <ShortcutsDialog onClose={list.close} returnFocus={list.returnFocus} />}
    </>
  );
}
