import { useCallback, useEffect, useId, useRef } from "react";
import { NavigationType, useBlocker } from "react-router";

import { Button } from "../components/ui";
import { FormDialog } from "../components/Dialog";
import { focusAgain, focusBefore, watchPresses } from "./focus";
import { unsavedNow, useUnsavedNow, type Unsaved } from "./state";

const something = (has: Unsaved | undefined) => has !== undefined && has !== "nothing";

// UnsavedGuard asks before somebody leaves a page with a form that has unsaved changes (ADR-0005): once in the layout, for links, shortcuts, Back and
// Forward alike. What replaces the address is the app's own doing, such as the way to the sign-in once a session has ended, and never asks.
export function UnsavedGuard() {
  const has = useUnsavedNow();
  const open = useRef(false);
  const stayed = useRef<Element | null>(null); // where the focus was before
  const left = useRef<Element | null>(null); // and where the click or the key put it
  const target = useRef<Element | null>(null);

  useEffect(watchPresses, []);

  // Closing or reloading the tab, or a link to another site: the browser asks, with its own words. It gets the listener only while there is something to
  // ask about, because a page with one can load slower on Back.
  const holds = something(has);
  useEffect(() => {
    if (!holds) return;
    const ask = (e: BeforeUnloadEvent) => {
      e.preventDefault();
    };
    window.addEventListener("beforeunload", ask);
    return () => {
      window.removeEventListener("beforeunload", ask);
    };
  }, [holds]);

  const blocker = useBlocker(({ currentLocation, nextLocation, historyAction }) => {
    if (!something(unsavedNow()) || historyAction === NavigationType.Replace) return false;
    if (currentLocation.pathname === nextLocation.pathname) return false;
    // With the question open, the focus is in it; Back and Forward work all the same.
    if (!open.current) {
      stayed.current =
        historyAction === NavigationType.Pop ? document.activeElement : focusBefore();
      left.current = document.activeElement;
      target.current = left.current;
    }
    return true;
  });

  // The form can go, or have nothing any more, without an answer: the session has ended, or another device stored the same.
  useEffect(() => {
    if (blocker.state !== "blocked") return;
    if (has === undefined) blocker.reset();
    else if (has === "nothing") blocker.proceed();
  }, [blocker, has]);

  const asks = blocker.state === "blocked" && holds;
  useEffect(() => {
    open.current = asks;
  }, [asks]);
  const returnFocus = useCallback(() => {
    focusAgain(target.current);
  }, []);

  if (!asks) return null;
  return (
    <Question
      returnFocus={returnFocus}
      onStay={() => {
        target.current = stayed.current;
        blocker.reset();
      }}
      onLeave={() => {
        target.current = left.current;
        blocker.proceed();
      }}
    />
  );
}

function Question({
  returnFocus,
  onStay,
  onLeave,
}: {
  returnFocus: () => void;
  onStay: () => void;
  onLeave: () => void;
}) {
  const text = useId();
  const stay = useRef<HTMLButtonElement>(null);
  return (
    <FormDialog
      title="Discard unsaved changes?"
      describedBy={text}
      firstFocus={stay}
      onClose={onStay}
      keep={false}
      returnFocus={returnFocus}
    >
      <div className="flex flex-col gap-4">
        <p id={text} className="text-sm">
          What you changed here isn't saved.
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button ref={stay} onClick={onStay}>
            Stay
          </Button>
          <Button variant="danger" onClick={onLeave}>
            Discard changes
          </Button>
        </div>
      </div>
    </FormDialog>
  );
}
