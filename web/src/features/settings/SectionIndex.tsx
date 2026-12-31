import { useEffect, useRef, type RefObject } from "react";
import { Link } from "react-router";

import { follow, useShortcut } from "../../shortcuts/actions";
import type { ShortcutId } from "../../shortcuts/registry";

export interface Section {
  id: string;
  label: string;
}

type Links = RefObject<Map<string, HTMLAnchorElement>>;

// useTab gives a shortcut a tab to open; undefined: there is none in that direction.
function useTab(id: ShortcutId, links: Links, tab: Section | undefined) {
  useShortcut(
    id,
    tab
      ? () => {
          follow(links.current.get(tab.id));
        }
      : null,
  );
}

// SectionIndex links the settings' tabs (docs/design.md, Settings): at the left from 1024 px up, a row above the
// page on smaller screens; the current tab is aria-current="page". On a phone the row scrolls sideways, and the
// current tab is scrolled fully into it whenever it changes (a tap, a key, the page's load): `nearest`, so nothing
// moves when it is already in view; smoothly by the row's scroll-behavior, which reduced motion turns off
// (index.css). Left and right (ADR-0036) do what a click on the tab before or after does, also while the row has the focus: it scrolls to that tab.
export function SectionIndex({
  sections,
  current,
}: {
  sections: readonly Section[];
  current: string;
}) {
  const links = useRef(new Map<string, HTMLAnchorElement>());
  useEffect(() => {
    links.current.get(current)?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [current]);
  const at = sections.findIndex(({ id }) => id === current);
  useTab("settings.previous", links, sections[at - 1]);
  useTab("settings.next", links, sections[at + 1]);
  return (
    <nav aria-label="Settings sections" className="mb-4 lg:sticky lg:top-8 lg:mb-0 lg:self-start">
      <ul className="-mx-1 flex scroll-smooth gap-1 overflow-x-auto px-1 pb-1 lg:mx-0 lg:flex-col lg:overflow-visible lg:px-0">
        {sections.map(({ id, label }) => (
          <li key={id} className="shrink-0">
            <Link
              ref={(link) => {
                if (link) links.current.set(id, link);
                else links.current.delete(id);
              }}
              to={`/settings/${id}`}
              aria-current={current === id ? "page" : undefined}
              className="text-muted hover:text-fg hover:bg-surface-2 aria-[current=page]:bg-accent-soft aria-[current=page]:text-accent block rounded-md px-3 py-1.5 text-sm font-medium whitespace-nowrap"
            >
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
