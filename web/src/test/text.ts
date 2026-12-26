// shownText is an element's text as a sighted reader sees it: without the parts only screen readers get (`sr-only`).
export function shownText(el: Element | undefined): string {
  if (!el) return "";
  const copy = el.cloneNode(true) as Element;
  for (const hidden of copy.querySelectorAll(".sr-only")) hidden.remove();
  return copy.textContent.replace(/\s+/g, " ").trim();
}

// said is an element's text as a screen reader gets it: without what is hidden from it (a cover's initials).
export function said(el: Element): string {
  const copy = el.cloneNode(true) as Element;
  for (const hidden of copy.querySelectorAll("[aria-hidden='true']")) hidden.remove();
  return copy.textContent;
}

// ticks are the labels under a chart's bars, those that have one.
export function ticks(): string[] {
  return [...document.querySelectorAll("[data-ticks] > *")]
    .map((t) => t.textContent)
    .filter((t) => t !== "");
}
