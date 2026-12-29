import { useState } from "react";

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
// old. pending is whether a save is running.
export function useChoices<T extends object>(stored: T, pending: boolean): Choices<T> {
  const [choices, setChoices] = useState<Partial<T>>({});
  const [changed, setChanged] = useState(false);
  const values = { ...stored, ...choices };
  return {
    values,
    changed,
    choose: (change) => {
      setChanged(true);
      setChoices((old) =>
        // Back at what is stored, it is no choice; during a save, what will be stored is known only at its end.
        without({ ...old, ...change }, (key, value) => !pending && stored[key] === value),
      );
    },
    saving: () => {
      setChanged(false);
      return () => {
        // What was sent is stored now; a field changed away from it during the save stays a choice.
        setChoices((now) => without(now, (key, value) => values[key] === value));
      };
    },
  };
}

function without<T extends object>(
  choices: Partial<T>,
  drop: (key: keyof T, value: unknown) => boolean,
): Partial<T> {
  return Object.fromEntries(
    Object.entries(choices).filter(([key, value]) => !drop(key as keyof T, value)),
  ) as Partial<T>;
}
