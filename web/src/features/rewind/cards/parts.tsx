import { createContext, useContext, type ReactNode } from "react";

import type { Schemas } from "../../../api/client";
import { Cover } from "../../home/TopList";
import { RewindCard } from "../Collage";

// UpdatedAt is when the cards were asked for last: a cover that couldn't be shown is tried again then (TopList's Picture).
export const UpdatedAt = createContext(0);

type Pictured = { name: string; cover: Schemas["Cover"] | null };

// Art is a cover as large as the box it is put in, in its large size, or the name's initials.
export function Art({ of, className = "" }: { of: Pictured; className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={`relative block shrink-0 overflow-hidden rounded-md ${className}`}
    >
      <Cover row={of} updatedAt={useContext(UpdatedAt)} lead />
    </span>
  );
}

// Lines is a card's list, its rows spread over the height: three of 36 px fill a card one row tall.
export function Lines({ children }: { children: ReactNode }) {
  return (
    <ol className="flex min-h-0 flex-1 flex-col justify-evenly [--row-art:2rem]">{children}</ol>
  );
}

// Line is one row: a small cover, a name over what is said of it, and a figure at the end.
export function Line({
  of,
  sub,
  value,
  rank,
}: {
  of: Pictured;
  sub?: string | null | undefined;
  value?: ReactNode;
  rank?: number;
}) {
  const updatedAt = useContext(UpdatedAt);
  return (
    <li className="flex h-[var(--line,2.25rem)] min-w-0 items-center gap-2.5">
      {rank !== undefined && (
        <span
          className={`w-3.5 shrink-0 text-right text-xs font-medium ${rank === 1 ? "text-accent" : "text-muted"}`}
        >
          {rank}
        </span>
      )}
      <Cover row={of} updatedAt={updatedAt} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm leading-[1.125rem] font-medium" title={of.name}>
          {of.name}
        </span>
        {sub && (
          <span className="text-muted truncate text-xs" title={sub}>
            {sub}
          </span>
        )}
      </span>
      {value && <span className="shrink-0 text-[0.8125rem]">{value}</span>}
    </li>
  );
}

// Fact is a card with one thing to say: a figure and what it is of, beside its cover where there is room for one.
export function Fact({
  title,
  figure,
  lines,
  of = [],
}: {
  title: string;
  figure: string;
  // lines are said under the figure, the first the most important, the last (a date) never shortened; an empty one is left out.
  lines: (string | null)[];
  of?: Pictured[];
}) {
  const [first, ...rest] = lines.filter((l) => l !== null);
  return (
    <RewindCard title={title}>
      <div className="@container flex min-h-0 flex-1 items-center">
        <div className="flex min-w-0 flex-1 items-center gap-4">
          {of.map((o) => (
            <Art
              key={o.name}
              of={o}
              className={`hidden size-20 @md:size-28 ${of.length > 1 ? "@md:block" : "@[13rem]:block"}`}
            />
          ))}
          <div className="flex min-w-0 flex-1 flex-col">
            <p
              data-figure
              className="truncate text-xl leading-8 font-semibold tracking-tight @[9rem]:text-2xl"
            >
              {figure}
            </p>
            {first && (
              // One line where two more follow: the last may need two.
              <p
                className={`text-sm font-medium ${rest.length > 1 ? "truncate" : "line-clamp-2"}`}
                title={first}
              >
                {first}
              </p>
            )}
            {rest.map((l, i) => (
              <p
                key={l}
                data-whole={i === rest.length - 1 || undefined}
                className={`text-muted text-[0.8125rem] ${i < rest.length - 1 ? "truncate" : "line-clamp-2"}`}
                title={l}
              >
                {l}
              </p>
            ))}
          </div>
        </div>
      </div>
    </RewindCard>
  );
}
