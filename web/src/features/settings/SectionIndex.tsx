import { Link } from "react-router";

export interface Section {
  id: string;
  label: string;
}

// SectionIndex links the settings' pages (docs/design.md, Settings): at the left from 1024 px up, a row above the
// page on smaller screens; the current page is aria-current="page".
export function SectionIndex({
  sections,
  current,
}: {
  sections: readonly Section[];
  current: string;
}) {
  return (
    <nav aria-label="Settings sections" className="mb-4 lg:sticky lg:top-8 lg:mb-0 lg:self-start">
      <ul className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1 lg:mx-0 lg:flex-col lg:overflow-visible lg:px-0">
        {sections.map(({ id, label }) => (
          <li key={id} className="shrink-0">
            <Link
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
