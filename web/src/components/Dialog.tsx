import { useEffect, useId, useRef, useState, type ReactNode, type RefObject } from "react";

import { CloseIcon } from "./icons";

// useDialogClose closes a modal on Esc (the dialog's cancel) and on a click on the scrim. The content fills the dialog,
// so a click on the dialog itself is on the scrim; so must its press be: a drag from the content to the scrim
// (selecting a name) ends in a click on the dialog too. The second click of a double click on what opened it
// (detail 2) lands on the scrim of the dialog the first one opened, and closes nothing. keep: only Esc closes it.
//
// Chrome closes a dialog on Esc in any case if nobody clicked or typed since the last Esc: its cancel can't be prevented then. onClose may only ask
// (the theme editor), so the dialog is shown again first, below whatever onClose opens, as if Esc had been an ordinary one.
export function useDialogClose(
  ref: RefObject<HTMLDialogElement | null>,
  onClose: () => void,
  keep = false,
) {
  const forced = useRef<{ focus: Element | null }>(undefined);
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    const cancel = (e: Event) => {
      if (e.target !== dialog) return; // a file field's cancel bubbles
      if (!e.cancelable) {
        forced.current = { focus: document.activeElement };
        return;
      }
      e.preventDefault();
      onClose();
    };
    const closed = () => {
      const by = forced.current;
      forced.current = undefined;
      if (!by) return; // by the page
      dialog.showModal();
      if (by.focus instanceof HTMLElement) by.focus.focus({ preventScroll: true });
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
    dialog.addEventListener("close", closed);
    dialog.addEventListener("mousedown", press);
    dialog.addEventListener("click", click);
    return () => {
      dialog.removeEventListener("cancel", cancel);
      dialog.removeEventListener("close", closed);
      dialog.removeEventListener("mousedown", press);
      dialog.removeEventListener("click", click);
    };
  }, [ref, onClose, keep]);
}

// scrollbarWidth is how much space a scrollbar takes up: none where it lies over the page (phones, macOS by default). Exactly,
// so from the box of what is inside: at a zoom it is no whole number of pixels.
function scrollbarWidth(): number {
  const probe = document.createElement("div");
  probe.style.cssText = "position:absolute;top:-99px;width:50px;height:50px;overflow-y:scroll";
  const inside = document.createElement("div");
  probe.append(inside);
  document.body.append(probe);
  const width = probe.getBoundingClientRect().width - inside.getBoundingClientRect().width;
  probe.remove();
  return width;
}

// showModal opens the dialog as a modal and returns what closes it. In between, --page-scrollbar is as wide as the scrollbar
// the page would have if it still scrolled, and index.css keeps that space free. The width is measured before the modal
// opens, while the page isn't locked; whether the page would have a scrollbar also while it is open, since the page can grow
// and the window can change. Only the value is set here: the lock is index.css's, so nothing can stay locked. Through the
// CSSOM, which the Content-Security-Policy allows, unlike a style attribute. A second one can lie over the first: the space is kept until both are closed.
let modals = 0;
export function showModal(dialog: HTMLDialogElement): () => void {
  const root = document.documentElement;
  const width = scrollbarWidth();
  const keep = (px: number) => {
    root.style.setProperty("--page-scrollbar", `${String(px)}px`);
  };
  // As a browser decides it: whether the page is too tall without a scrollbar. With the space kept free it can be shorter (the
  // overview's covers are as tall as wide), and asking then would switch it on and off for ever.
  const measure = () => {
    keep(0);
    if (root.scrollHeight > root.clientHeight) keep(width);
  };
  if (!dialog.open) dialog.showModal();
  modals++;
  measure();
  window.addEventListener("resize", measure);
  const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
  observer?.observe(document.body);
  return () => {
    window.removeEventListener("resize", measure);
    observer?.disconnect();
    dialog.close();
    modals--;
    if (modals === 0) root.style.removeProperty("--page-scrollbar");
  };
}

// ModalBody is the scrolling part of a modal titled title. While its content is taller than it, it is a Tab stop with a name,
// so the keys scroll it in every browser. It is checked again when the content or the window changes size: rows load after
// the modal opened, a phone is turned. Otherwise it is no Tab stop, but it can still hold the focus (-1): if it stops
// scrolling while it has it, the focus stays in the modal. Its focus ring is in index.css.
export function ModalBody({
  title,
  className = "",
  children,
}: {
  title: string;
  className?: string;
  children: ReactNode;
}) {
  const body = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const [scrolls, setScrolls] = useState(false);
  useEffect(() => {
    const el = body.current;
    if (!el || !content.current) return;
    const measure = () => {
      setScrolls(el.scrollHeight > el.clientHeight);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    observer.observe(content.current);
    return () => {
      observer.disconnect();
    };
  }, []);
  return (
    <div className="relative isolate flex min-h-0 flex-1 flex-col md:rounded-b-xl">
      <div
        ref={body}
        data-modal-body
        role={scrolls ? "group" : undefined}
        aria-label={scrolls ? `Content of ${title}` : undefined}
        // Scrolled with the keyboard too.
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
        tabIndex={scrolls ? 0 : -1}
        className={`min-h-0 flex-1 overflow-y-auto overscroll-contain rounded-[inherit] p-5 ${className}`}
      >
        <div ref={content}>{children}</div>
      </div>
    </div>
  );
}

// FormDialog is a modal for a short task (docs/design.md, Modals): 640 px, a sheet at the bottom on phones. Focus starts
// in it; returnFocus, which never changes, puts it back on what opened it when it closes, without scrolling to it (Safari doesn't focus a clicked button, so
// the dialog can't tell). keep: something is unsaved, so a click beside it doesn't close it. firstFocus: what has the focus as it opens, instead of its first
// button. describedBy: the text that is read out with its title.
export function FormDialog({
  title,
  describedBy,
  firstFocus,
  onClose,
  keep,
  returnFocus,
  children,
}: {
  title: string;
  describedBy?: string;
  firstFocus?: RefObject<HTMLElement | null>;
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
    firstFocus?.current?.focus();
    return () => {
      close?.();
      returnFocus();
    };
  }, [returnFocus, firstFocus]);
  useDialogClose(ref, onClose, keep);
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      aria-describedby={describedBy}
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
        <ModalBody title={title}>{children}</ModalBody>
      </div>
    </dialog>
  );
}
