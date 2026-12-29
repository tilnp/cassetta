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
// old. pending is whether a save is running: what is stored after it isn't known before its end. At any other time a choice that equals what is
// stored is none, however it came to be: switched back, saved, or stored by another device.
export function useChoices<T extends object>(stored: T, pending: boolean): Choices<T> {
  const [choices, setChoices] = useState<Partial<T>>({});
  const [changed, setChanged] = useState(false);
  const open = pending ? choices : without(choices, (key, value) => stored[key] === value);
  if (Object.keys(open).length < Object.keys(choices).length) setChoices(open); // renders again at once
  const values = { ...stored, ...open };
  return {
    values,
    changed,
    choose: (change) => {
      setChanged(true);
      setChoices((old) => ({ ...old, ...change }));
    },
    saving: () => {
      setChanged(false);
      return () => {
        // What was sent is stored now, a text maybe in other words ("012" as 12); a field changed away from it during the save stays a choice.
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
