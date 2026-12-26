import { useEffect, useId, useRef, useState, type ReactNode } from "react";

import { InfoIcon } from "./icons";

// InfoButton explains what is beside it (docs/design.md, Info button): a small popover, opened by a click, a tap or the keyboard,
// and while a mouse is on the button or on the text. Esc, a click elsewhere and leaving it with the keyboard close it. A live
// region holds the text, so it is read out when it appears. The popover hangs under the nearest positioned element around the
// button, at most as wide.
export function InfoButton({ label, children }: { label: string; children: ReactNode }) {
  const ref = useRef<HTMLSpanElement>(null);
  const id = useId();
  const pressed = useRef(false); // the last thing used was a pointer, not a key
  const [pinned, setPinned] = useState(false);
  const [hovered, setHovered] = useState(false);
  const open = pinned || hovered;

  function close() {
    setPinned(false);
    setHovered(false);
  }

  useEffect(() => {
    if (!open) return;
    // On the document: a mouse can open it without the focus being here.
    const key = (e: KeyboardEvent) => {
      pressed.current = false;
      if (e.key === "Escape") close();
    };
    const outside = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) close();
    };
    document.addEventListener("keydown", key);
    document.addEventListener("pointerdown", outside);
    return () => {
      document.removeEventListener("keydown", key);
      document.removeEventListener("pointerdown", outside);
    };
  }, [open]);

  return (
    <span
      ref={ref}
      role="none" // a frame around the two: what is in it is operated
      onPointerEnter={(e) => {
        if (e.pointerType === "mouse") setHovered(true);
      }}
      onPointerLeave={() => {
        setHovered(false);
      }}
      onPointerDown={() => {
        pressed.current = true;
      }}
      onBlur={(e) => {
        // A press in here can take the focus out of it: to the page, from the text, and in Safari from the button too.
        if (!pressed.current && !e.currentTarget.contains(e.relatedTarget)) setPinned(false);
      }}
    >
      <button
        type="button"
        aria-label={label}
        aria-expanded={open}
        aria-controls={id}
        onClick={() => {
          if (pinned) close();
          else setPinned(true);
        }}
        // 24 px to press, in a line that stays 20 px tall.
        className="text-muted hover:text-fg -my-0.5 flex size-6 items-center justify-center rounded-md"
      >
        <InfoIcon size={16} />
      </button>
      {/* As wide as there is room, and only the text itself takes the mouse, with the gap above it. */}
      <span
        id={id}
        role="status"
        className={open ? "pointer-events-none absolute inset-x-0 top-full z-30 flex" : ""}
      >
        {open && (
          <span className="pointer-events-auto max-w-72 pt-1">
            <span className="border-border bg-surface shadow-float block rounded-md border px-3 py-2 text-[0.8125rem] leading-5">
              {children}
            </span>
          </span>
        )}
      </span>
    </span>
  );
}
