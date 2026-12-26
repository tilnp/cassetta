import { Link, type To } from "react-router";

const TRACK = "bg-surface-2 flex w-full gap-0.5 rounded-lg p-[0.1875rem] md:w-auto";
const SEGMENT =
  "flex min-h-8 flex-1 items-center justify-center rounded-md px-1.5 text-[0.8125rem] font-medium whitespace-nowrap transition-colors md:flex-none md:px-3";

// Segments is a segmented control of links (docs/design.md, Segmented control): the address holds the choice, so back, reload
// and shared links keep it. On phones the segments share the width.
export function Segments({
  label,
  items,
}: {
  label: string;
  items: { key: string; to: To; label: string; title?: string; current: boolean }[];
}) {
  return (
    <nav aria-label={label} className="flex w-full justify-center md:w-auto">
      <ul className={TRACK}>
        {items.map(({ key, to, label: text, title, current }) => (
          <li key={key} className="flex flex-1 md:flex-none">
            <Link
              to={to}
              title={title}
              aria-current={current ? "true" : undefined}
              className={`${SEGMENT} ${current ? "bg-accent-soft text-accent" : "text-muted hover:text-fg"}`}
            >
              {text}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

// SegmentsSkeleton is the control's loading layout with the segments' names known: as wide as they will be.
export function SegmentsSkeleton({ labels }: { labels: string[] }) {
  return (
    <div aria-hidden="true" className="flex w-full justify-center md:w-auto">
      <div className={TRACK}>
        {labels.map((text) => (
          <span
            key={text}
            data-skeleton="segment"
            className={`${SEGMENT} bg-skeleton animate-pulse text-transparent`}
          >
            {text}
          </span>
        ))}
      </div>
    </div>
  );
}
