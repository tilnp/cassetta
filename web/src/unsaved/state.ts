import { useId, useLayoutEffect, useSyncExternalStore } from "react";

// What the settings form on the page has that isn't stored (ADR-0005). It is undefined while there is no form that could have something.
//
// saving: all of it is on its way to the server. changed-since: a save runs, and something was changed after it had begun.
export type Unsaved = "nothing" | "changed" | "saving" | "changed-since";

// One form: no page has two that can have unsaved changes. With a second one all of them must count, and unsaved changes in one come before a save that
// runs in the other (ADR-0005).
let form: { id: string; has: Unsaved } | undefined;
const listeners = new Set<() => void>();

function tell(next: typeof form) {
  form = next;
  for (const heard of listeners) heard();
}

export const unsavedNow = () => form?.has;
export const formNow = () => form;

// isUnsaved says whether leaving now would lose something, or doesn't know yet that it won't.
export const isUnsaved = (has: Unsaved | undefined): has is Exclude<Unsaved, "nothing"> =>
  has !== undefined && has !== "nothing";

// onUnsaved calls heard after each change, until the function it returns is called.
export function onUnsaved(heard: () => void): () => void {
  listeners.add(heard);
  return () => {
    listeners.delete(heard);
  };
}

// useFormNow is what the form on the page has, and which form that is.
export const useFormNow = () => useSyncExternalStore(onUnsaved, formNow);

// useUnsaved says what a form has, for as long as it is on the page. Settings' forms do it through useChoices.
export function useUnsaved(has: Unsaved) {
  const id = useId();
  useLayoutEffect(() => {
    tell({ id, has });
  }, [id, has]);
  useLayoutEffect(
    () => () => {
      if (form?.id === id) tell(undefined);
    },
    [id],
  );
}
