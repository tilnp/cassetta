import type { Locator } from "@playwright/test";

// cutOff is what a reader can't read in root: a heading or a figure ([data-figure], [data-whole], and every number in any text) that is
// shortened or cut, any text that its box cuts through or that is outside its card, a page that scrolls sideways, and texts that run into each other. Names may be shortened (docs/design.md, Long names), so made-up ones have no
// digits. What scrolls isn't cut.
export const cutOff = (root: Locator): Promise<string[]> =>
  root.evaluate((top) => {
    interface Seen {
      said: string;
      line: Element;
      text: Node;
      box: DOMRect;
    }
    const problems = new Set<string>();
    const nameOf = (el: Element) =>
      el.closest("[data-card]")?.getAttribute("data-card") ??
      el.closest("[data-geometry]")?.getAttribute("data-geometry") ??
      "page";
    // Where a shortened line's "…" may start. Then without it: a browser says other boxes for a text that ends in one.
    const ellipses = new Map<Element, number>();
    for (const a of [top, ...top.querySelectorAll("*")]) {
      const s = getComputedStyle(a);
      if (s.textOverflow === "ellipsis" && a.scrollWidth > a.clientWidth)
        ellipses.set(a, a.getBoundingClientRect().right - parseFloat(s.fontSize));
      const shortened =
        ellipses.has(a) || (s.webkitLineClamp !== "none" && a.scrollHeight > a.clientHeight + 1);
      if (shortened && !a.closest("[title]"))
        problems.add(
          `${nameOf(a)}: "${(a.textContent ?? "").slice(0, 50)}" is shortened without a title`,
        );
    }
    const plain = new CSSStyleSheet();
    plain.replaceSync("* { text-overflow: clip !important }");
    const sheets = document.adoptedStyleSheets;
    document.adoptedStyleSheets = [...sheets, plain];
    const seen: Seen[] = [];
    const walker = document.createTreeWalker(top, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const el = node.parentElement;
      const text = node.textContent ?? "";
      if (!el || !text.trim() || el.closest(".sr-only, svg, option, [role=tooltip]")) continue;
      if (el.classList.contains("place-items-center")) continue; // a cover's initials, under the cover
      if (!el.checkVisibility({ visibilityProperty: true })) continue;

      // What the text is cut by: every box around it that hides what is outside, up to one that scrolls. And what of it shows.
      const cut = { left: -Infinity, right: Infinity, top: -Infinity, bottom: Infinity };
      const shown = { ...cut };
      let ellipsis = Infinity;
      let [scrolls, shortened, clamped] = [false, false, false];
      for (let a: Element | null = el; a && a !== document.body; a = a.parentElement) {
        const s = getComputedStyle(a);
        if (s.webkitLineClamp !== "none") clamped = true;
        // A card holds its text, whether or not it hides what is outside.
        const card = a.matches("section, [role=dialog]");
        if (s.display === "inline" || (s.overflowX === "visible" && !card)) continue;
        if (["nowrap", "pre"].includes(s.whiteSpace)) shortened = true;
        if (s.overflowY === "auto" || s.overflowX === "auto") scrolls = true;
        const b = a.getBoundingClientRect();
        for (const box of scrolls ? [shown] : [shown, cut]) {
          box.left = Math.max(box.left, b.left);
          box.right = Math.min(box.right, b.right);
          box.top = Math.max(box.top, b.top);
          box.bottom = Math.min(box.bottom, b.bottom);
        }
        ellipsis = Math.min(ellipsis, ellipses.get(a) ?? Infinity);
      }

      const range = document.createRange();
      const boxes = (from: number, to: number) => {
        range.setStart(node, from);
        range.setEnd(node, to);
        return [...range.getClientRects()].filter((r) => r.width > 0);
      };
      const whole = el.closest("h1, h2, h3, [data-figure], [data-whole]") !== null;
      const parts = whole
        ? [[0, text.length] as const]
        : [...text.matchAll(/\d[\d,.:]*%?/g)].map((m) => [m.index, m.index + m[0].length] as const);
      for (const [from, to] of parts)
        for (const r of boxes(from, to))
          if (
            r.left < cut.left - 1 ||
            r.right > Math.min(cut.right + 1, ellipsis) ||
            r.top < cut.top - 3 || // a line's box may be taller than its line
            r.bottom > cut.bottom + 3
          )
            problems.add(
              `${nameOf(el)}: "${text.slice(from, to)}" of "${text.slice(0, 50)}" is cut`,
            );

      for (const r of boxes(0, text.length)) {
        // Of a name what is beside its line may be gone, never a part of the line's height.
        const across = !shortened && !clamped && (r.left < cut.left - 1 || r.right > cut.right + 1);
        const down = !clamped && (r.top < cut.top - 3 || r.bottom > cut.bottom + 3);
        if (across || down) problems.add(`${nameOf(el)}: "${text.slice(0, 50)}" is cut`);
        const [l, t] = [Math.max(r.left, shown.left), Math.max(r.top, shown.top)];
        const box = new DOMRect(
          l,
          t,
          Math.min(r.right, shown.right) - l,
          Math.min(r.bottom, shown.bottom) - t,
        );
        if (box.width > 0 && box.height > 0)
          seen.push({ said: text.slice(0, 50), line: el, text: node, box });
      }
    }
    const { scrollWidth, clientWidth } = document.documentElement;
    if (scrollWidth > clientWidth)
      problems.add(`the page is ${String(scrollWidth - clientWidth)} px too wide`);
    if (seen.length === 0) problems.add("no text at all");
    seen.forEach((a, i) => {
      for (const b of seen.slice(i + 1)) {
        if (a.text === b.text) continue;
        const across = Math.min(a.box.right, b.box.right) - Math.max(a.box.left, b.box.left);
        const down = Math.min(a.box.bottom, b.box.bottom) - Math.max(a.box.top, b.box.top);
        // Tight lines' boxes touch; words on one another share half a line.
        if (across > 1 && down > Math.min(a.box.height, b.box.height) / 2)
          problems.add(`${nameOf(a.line)}: "${a.said}" is on "${b.said}"`);
      }
    });
    document.adoptedStyleSheets = sheets;
    return [...problems];
  });
