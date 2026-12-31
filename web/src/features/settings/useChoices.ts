import { useState } from "react";

import { useUnsaved, type Unsaved } from "../../unsaved/state";

// Choices are what a settings form holds: its fields' values, and which of them aren't saved yet.
export interface Choices<T extends object> {
  values: T; // what the form shows and sends
  changed: boolean; // since the last save began: "Saved" says nothing of these values then
  choose: (change: Partial<T>) => void;
  // saving is called as a save begins; what it returns, once the save has succeeded.
  saving: () => () => void;
}

// useChoices keeps the fields of a settings form that were changed since the last save, over what is stored: every other field follows the
// stored settings, also when another tab or device changes them while the form is open, so a save never brings back a value the page knows to be
// old. pending is whether a save is running: what is stored after it isn't known before its end. At any other time a choice that equals what is
// stored is none, however it came to be: switched back, saved, or stored by another device.
//
// It also says what the form has that isn't stored, so that leaving the page asks first (ADR-0005). coming is what a job of the server will have stored
// when it is done: nobody can lose that by leaving.
export function useChoices<T extends object>(
  stored: T,
  pending: boolean,
  coming?: Partial<T>,
): Choices<T> {
  const [choices, setChoices] = useState<Partial<T>>({});
  const [changed, setChanged] = useState(false);
  const [sent, setSent] = useState<T>(); // by the last save
  const open = pending ? choices : without(choices, (key, value) => stored[key] === value);
  if (Object.keys(open).length < Object.keys(choices).length) setChoices(open); // renders again at once
  const values = { ...stored, ...open };
  const own = without(open, (key, value) => coming?.[key] === value);
  useUnsaved(unsaved(own, pending && !coming, sent));
  return {
    values,
    changed,
    choose: (change) => {
      setChanged(true);
      setChoices((old) => ({ ...old, ...change }));
    },
    saving: () => {
      setChanged(false);
      setSent(values);
      return () => {
        // What was sent is stored now, a text maybe in other words ("012" as 12); a field changed away from it during the save stays a choice.
        setChoices((now) => without(now, (key, value) => values[key] === value));
      };
    },
  };
}

function unsaved<T extends object>(
  open: Partial<T>,
  pending: boolean,
  sent: T | undefined,
): Unsaved {
  if (Object.keys(open).length === 0) return "nothing";
  if (!pending) return "changed";
  const since = without(open, (key, value) => sent?.[key] === value);
  return Object.keys(since).length === 0 ? "saving" : "changed-since";
}

function without<T extends object>(
  choices: Partial<T>,
  drop: (key: keyof T, value: unknown) => boolean,
): Partial<T> {
  return Object.fromEntries(
    Object.entries(choices).filter(([key, value]) => !drop(key as keyof T, value)),
  ) as Partial<T>;
}
