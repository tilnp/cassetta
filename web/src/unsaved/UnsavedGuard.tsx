import { useCallback, useEffect, useId, useRef, useState } from "react";
import { NavigationType, useBlocker } from "react-router";

import { Button } from "../components/ui";
import { FormDialog } from "../components/Dialog";
import { focusAgain, focusBefore, watchPresses } from "./focus";
import { unsavedNow, useUnsavedNow, type Unsaved } from "./state";

// A save that ends sooner shows nothing (owner, 2026-12-31).
const WAIT_MS = 300;

const something = (has: Unsaved | undefined): has is Exclude<Unsaved, "nothing"> =>
  has !== undefined && has !== "nothing";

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

  const held = blocker.state === "blocked";
  const failed = useFailed(held, has);
  const late = useLate(held && has === "saving");
  const asks = held && something(has) && (has !== "saving" || late);
  useEffect(() => {
    open.current = asks;
  }, [asks]);
  const returnFocus = useCallback(() => {
    focusAgain(target.current);
  }, []);

  if (!asks) return null;
  return (
    <Question
      about={failed ? "failed" : has}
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

// useFailed says whether the save that somebody waits for has failed: everything it had sent is unsaved again.
function useFailed(held: boolean, has: Unsaved | undefined): boolean {
  const [last, setLast] = useState({ held, has, failed: false });
  if (last.held === held && last.has === has) return last.failed;
  const failed = held && has === "changed" && last.has === "saving";
  setLast({ held, has, failed }); // renders again at once
  return failed;
}

// useLate says whether waits has been true for longer than nobody needs to know about.
function useLate(waits: boolean): boolean {
  const [late, setLate] = useState(false);
  useEffect(() => {
    if (!waits) return;
    const timer = setTimeout(() => {
      setLate(true);
    }, WAIT_MS);
    return () => {
      clearTimeout(timer);
      setLate(false);
    };
  }, [waits]);
  return late;
}

const DISCARD = { title: "Discard unsaved changes?", leave: "Discard changes" };
const QUESTIONS = {
  changed: { ...DISCARD, text: "What you changed here isn't saved." },
  "changed-since": {
    ...DISCARD,
    text: "Your save is on its way. What you changed since then isn't saved.",
  },
  failed: { ...DISCARD, text: "Saving didn't work. Your changes aren't saved." },
  saving: {
    title: "Leave before it is saved?",
    leave: "Leave anyway",
    text: "Your changes are still being saved. If you leave now, you won't see whether that worked.",
  },
};

function Question({
  about,
  returnFocus,
  onStay,
  onLeave,
}: {
  about: keyof typeof QUESTIONS;
  returnFocus: () => void;
  onStay: () => void;
  onLeave: () => void;
}) {
  const { title, leave, text } = QUESTIONS[about];
  const id = useId();
  const stay = useRef<HTMLButtonElement>(null);
  return (
    <FormDialog
      title={title}
      describedBy={id}
      firstFocus={stay}
      onClose={onStay}
      keep={false}
      returnFocus={returnFocus}
    >
      <div className="flex flex-col gap-4">
        <p id={id} aria-live="polite" className="text-sm">
          {text}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button ref={stay} onClick={onStay}>
            Stay
          </Button>
          <Button variant="danger" onClick={onLeave}>
            {leave}
          </Button>
        </div>
      </div>
    </FormDialog>
  );
}
