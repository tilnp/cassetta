import { useEffect, useId, useRef, type ReactNode, type RefObject } from "react";

import { CloseIcon } from "./icons";

// useDialogClose closes a modal on Esc (the dialog's cancel) and on a click on the scrim. The content fills the dialog,
// so a click on the dialog itself is on the scrim; so must its press be: a drag from the content to the scrim
// (selecting a name) ends in a click on the dialog too. The second click of a double click on what opened it
// (detail 2) lands on the scrim of the dialog the first one opened, and closes nothing. keep: only Esc closes it.
export function useDialogClose(
  ref: RefObject<HTMLDialogElement | null>,
  onClose: () => void,
  keep = false,
) {
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    const cancel = (e: Event) => {
      if (e.target !== dialog) return; // a file field's cancel bubbles
      e.preventDefault();
      onClose();
    };
    let pressed: EventTarget | null = null;
    const press = (e: MouseEvent) => {
      pressed = e.target;
    };
    const click = (e: MouseEvent) => {
      if (!keep && e.target === dialog && pressed === dialog && e.detail < 2) onClose();
    };
    dialog.addEventListener("cancel", cancel);
    dialog.addEventListener("mousedown", press);
    dialog.addEventListener("click", click);
    return () => {
      dialog.removeEventListener("cancel", cancel);
      dialog.removeEventListener("mousedown", press);
      dialog.removeEventListener("click", click);
    };
  }, [ref, onClose, keep]);
}

// scrollbarWidth is how much space a scrollbar takes up: none where it lies over the page (phones, macOS by default).
function scrollbarWidth(): number {
  const probe = document.createElement("div");
  probe.style.cssText = "position:absolute;top:-99px;width:50px;height:50px;overflow-y:scroll";
  document.body.append(probe);
  const width = probe.offsetWidth - probe.clientWidth;
  probe.remove();
  return width;
}

// showModal opens the dialog as a modal and returns what closes it. In between, --page-scrollbar is as wide as the scrollbar
// the page would have if it still scrolled, and index.css keeps that space free. The width is measured before the modal
// opens, while the page isn't locked; whether the page would have a scrollbar also while it is open, since the page can grow
// and the window can change. Only the value is set here: the lock is index.css's, so nothing can stay locked. Through the
// CSSOM, which the Content-Security-Policy allows, unlike a style attribute.
export function showModal(dialog: HTMLDialogElement): () => void {
  const root = document.documentElement;
  const width = scrollbarWidth();
  const measure = () => {
    const scrolls = root.scrollHeight > root.clientHeight;
    root.style.setProperty("--page-scrollbar", `${String(scrolls ? width : 0)}px`);
  };
  measure();
  if (!dialog.open) dialog.showModal();
  window.addEventListener("resize", measure);
  const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
  observer?.observe(document.body);
  return () => {
    window.removeEventListener("resize", measure);
    observer?.disconnect();
    dialog.close();
    root.style.removeProperty("--page-scrollbar");
  };
}

// FormDialog is a modal for a short task (docs/design.md, Modals): 640 px, a sheet at the bottom on phones. Focus starts
// in it; returnFocus, which never changes, puts it back on what opened it when it closes, without scrolling to it (Safari doesn't focus a clicked button, so
// the dialog can't tell). keep: something is unsaved, so a click beside it doesn't close it.
export function FormDialog({
  title,
  onClose,
  keep,
  returnFocus,
  children,
}: {
  title: string;
  onClose: () => void;
  keep: boolean;
  returnFocus: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const dialog = ref.current;
    const close = dialog && showModal(dialog);
    return () => {
      close?.();
      returnFocus();
    };
  }, [returnFocus]);
  useDialogClose(ref, onClose, keep);
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      className="bg-surface text-fg shadow-float m-0 mt-auto max-h-[90dvh] w-full max-w-none rounded-t-xl p-0 open:flex md:m-auto md:max-h-[calc(100dvh-4rem)] md:w-160 md:rounded-xl"
    >
      <div className="flex min-h-0 w-full flex-col">
        <div className="border-border flex shrink-0 items-center justify-between gap-3 border-b px-5 py-3">
          <h2 id={id} className="text-[0.9375rem] leading-5 font-semibold">
            {title}
          </h2>
          <button
            type="button"
            aria-label="Close"
            title="Close"
            onClick={onClose}
            className="text-muted hover:bg-surface-2 hover:text-fg -mr-2 grid size-8 place-items-center rounded-md pointer-coarse:size-10"
          >
            <CloseIcon />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-5">{children}</div>
      </div>
    </dialog>
  );
}
