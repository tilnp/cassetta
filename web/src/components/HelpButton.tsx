import { useCallback, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

import { FormDialog } from "./Dialog";
import { HelpIcon } from "./icons";

// HelpButton explains what it is beside in a modal of that name (docs/design.md, Help button), where the explanation needs more
// room than an InfoButton's line. The modal is in the page's body: a button may be in a form's legend. disabled: while
// the page around it is a loading one, whose end would take the open modal with it.
export function HelpButton({
  about,
  disabled = false,
  children,
}: {
  about: string;
  disabled?: boolean;
  children: ReactNode;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const close = useCallback(() => {
    setOpen(false);
  }, []);
  const returnFocus = useCallback(() => {
    button.current?.focus({ preventScroll: true });
  }, []);
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label={`Help: ${about}`}
        aria-haspopup="dialog"
        disabled={disabled}
        onClick={() => {
          setOpen(true);
        }}
        // 24 px to press, 40 px for a finger, in a line that stays 20 px tall.
        className="text-muted enabled:hover:text-fg -my-0.5 inline-flex size-6 shrink-0 items-center justify-center rounded-md disabled:opacity-60 pointer-coarse:-my-2.5 pointer-coarse:size-10"
      >
        <HelpIcon size={16} />
      </button>
      {open &&
        createPortal(
          <FormDialog title={about} onClose={close} keep={false} returnFocus={returnFocus}>
            {children}
          </FormDialog>,
          document.body,
        )}
    </>
  );
}
