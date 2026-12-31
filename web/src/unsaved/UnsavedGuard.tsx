import { useCallback, useEffect, useEffectEvent, useId, useRef, useState } from "react";
import { NavigationType, useBlocker } from "react-router";

import { Button } from "../components/ui";
import { FormDialog } from "../components/Dialog";
import { forgetAsked, useAsked } from "./ask";
import { focusAgain, leavingFrom, markLeaving, watchPresses } from "./focus";
import { formNow, isUnsaved, useFormNow, type Unsaved } from "./state";

// A save that ends sooner shows nothing (owner, 2026-12-31).
const WAIT_MS = 300;

// samePage: the router takes both for the same address, so its form stays.
const samePage = (a: string, b: string) => page(a) === page(b);
const page = (path: string) => path.replace(/\/+$/, "").toLowerCase();

// UnsavedGuard asks before somebody leaves a page with a form that has unsaved changes (ADR-0005): once in the layout, for links, shortcuts, Back and
// Forward alike. What replaces the address is the app's own doing, such as the way to the sign-in once a session has ended, and never asks.
export function UnsavedGuard() {
  const form = useFormNow();
  const has = form?.has;
  const open = useRef(false);
  const target = useRef<Element | null>(null);

  useEffect(watchPresses, []);

  // Closing or reloading the tab, or a link to another site: the browser asks, with its own words. It gets the listener only while there is something to
  // ask about, because a page with one can load slower on Back.
  const holds = isUnsaved(has);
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
    if (!isUnsaved(formNow()?.has) || historyAction === NavigationType.Replace) return false;
    if (samePage(currentLocation.pathname, nextLocation.pathname)) return false;
    // With the question open, the focus is in it; Back and Forward work all the same. While it waits, only the last thing somebody wanted counts.
    if (!open.current) {
      markLeaving(historyAction === NavigationType.Pop);
      forgetAsked();
    }
    return true;
  });

  const asked = useAsked();
  // The router tells of an answer a moment later: until then this still is the navigation it was, but a second answer to it would throw.
  const answered = useRef<unknown>(undefined);
  const blocked = blocker.state === "blocked";
  const held = blocked || asked !== undefined;
  // once says whether it is the first answer to the navigation that is held back.
  const once = () => {
    if (answered.current === blocker) return false;
    answered.current = blocker;
    return true;
  };
  const stay = () => {
    forgetAsked();
    if (blocked && once()) blocker.reset();
  };
  const leave = () => {
    forgetAsked();
    if (!blocked) asked?.();
    else if (once()) blocker.proceed();
  };

  // Without an answer the form can have nothing any more: saved, or another device stored the same. Or it can go, also with another one in its place at once,
  // which has nothing yet: the session has ended, or a restore has replaced everything.
  const first = useRef<string>(undefined);
  const settle = useEffectEvent(() => {
    if (!held) {
      first.current = undefined;
      return;
    }
    first.current ??= form?.id;
    if (has === undefined || form?.id !== first.current) stay();
    else if (has === "nothing") leave();
  });
  useEffect(() => {
    settle();
  }, [held, has, form?.id]);

  // Asked for after a navigation that still waits: that one is over.
  const last = useEffectEvent(() => {
    if (asked && blocked && !open.current && once()) blocker.reset();
  });
  useEffect(() => {
    last();
  }, [asked]);

  const failed = useFailed(held, has);
  const late = useLate(held && has === "saving");
  const asks = held && isUnsaved(has) && (has !== "saving" || late);
  useEffect(() => {
    open.current = asks;
    if (asks) target.current = leavingFrom().leave;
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
        target.current = leavingFrom().stay;
        stay();
      }}
      onLeave={leave}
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
