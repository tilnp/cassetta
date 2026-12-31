import { useEffect, useState } from "react";

import { useShortcutsOn } from "../api/shortcuts";
import { actionOf } from "./actions";
import { SHORTCUTS } from "./registry";
import { matches, mayFire } from "./rules";

const SAID_MS = 5000; // read out by then; left in the page, it would be found there later, when it is no longer true

// Shortcuts is the page's only listener for keyboard shortcuts (ADR-0036), and the line that says what one of them chose. The layout has it once.
export function Shortcuts() {
  const on = useShortcutsOn();
  const [said, setSaid] = useState("");

  useEffect(() => {
    if (!on) return;
    const press = (e: KeyboardEvent) => {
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
    <p
      aria-live="polite"
      data-shortcuts={on === undefined ? "unknown" : on ? "on" : "off"}
      className="sr-only"
    >
      {said}
    </p>
  );
}
