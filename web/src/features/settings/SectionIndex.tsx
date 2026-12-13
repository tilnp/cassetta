import { useEffect, useState } from "react";
import { useLocation } from "react-router";

export interface Section {
  id: string;
  label: string;
}

// The section whose top has passed this line (px from the window's top) is the one in view.
const LINE = 120;

function inView(sections: readonly Section[], named: string): string | undefined {
  let current = sections[0]?.id;
  for (const { id } of sections) {
    const el = document.getElementById(id);
    if (el && el.getBoundingClientRect().top <= LINE) current = id;
  }
  // At the bottom of the page the last sections can't scroll up to the line: the last one is in view.
  const bottom = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2;
  if (bottom) current = sections.at(-1)?.id ?? current;
  // The section the address names (a link to /settings#data, an index link) is in view while its top is at the line,
  // or anywhere on screen at the bottom of the page, where it couldn't scroll up to the line.
  const target = sections.some(({ id }) => id === named) ? document.getElementById(named) : null;
  if (target) {
    const top = target.getBoundingClientRect().top;
    if (top >= 0 && (top <= LINE || (bottom && top < window.innerHeight))) current = named;
  }
  return current;
}

// SectionIndex lists a page's sections as anchor links (docs/design.md): sticky at the left from 1024 px up, a row
// above the sections on smaller screens; the section in view is aria-current="location", the one the address names
// when it is on screen. It looks the sections up by id on every scroll, so it keeps working when a skeleton is
// replaced by the loaded section.
export function SectionIndex({ sections }: { sections: readonly Section[] }) {
  const named = useLocation().hash.slice(1);
  const [current, setCurrent] = useState<string | undefined>(sections[0]?.id);
  useEffect(() => {
    let frame = 0;
    const update = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        setCurrent(inView(sections, named));
      });
    };
    update();
    window.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    window.addEventListener("hashchange", update);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
      window.removeEventListener("hashchange", update);
    };
  }, [sections, named]);

  return (
    <nav aria-label="Settings sections" className="mb-4 lg:sticky lg:top-8 lg:mb-0 lg:self-start">
      <ul className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1 lg:mx-0 lg:flex-col lg:overflow-visible lg:px-0">
        {sections.map(({ id, label }) => (
          <li key={id} className="shrink-0">
            <a
              href={`#${id}`}
              aria-current={current === id ? "location" : undefined}
              className="text-muted hover:text-fg hover:bg-surface-2 aria-[current=location]:bg-accent-soft aria-[current=location]:text-accent block rounded-md px-3 py-1.5 text-sm font-medium whitespace-nowrap"
            >
              {label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}
