import { Fragment, useState } from "react";

import { Card } from "../../components/ui";
import type { Block, Inline, Item } from "./changelog";
import { readReleaseNotes } from "./releaseNotes";

// The notes never change while the page is open, so their places are their keys.

function Texts({ of }: { of: readonly Inline[] }) {
  return of.map((part, i) => {
    if (typeof part === "string") return <Fragment key={i}>{part}</Fragment>;
    if ("code" in part)
      return (
        <code key={i} className="bg-surface-2 rounded-sm px-1 py-0.5 font-mono text-[0.8125rem]">
          {part.code}
        </code>
      );
    if ("strong" in part)
      return (
        <strong key={i} className="font-semibold">
          <Texts of={part.strong} />
        </strong>
      );
    return (
      <a
        key={i}
        href={part.href}
        target="_blank"
        rel="noopener noreferrer"
        className="text-accent underline underline-offset-2"
      >
        <Texts of={part.label} />
      </a>
    );
  });
}

function Items({ of }: { of: readonly Item[] }) {
  return (
    <ul className="flex list-disc flex-col gap-2 pl-5">
      {of.map(({ text, items }, i) => (
        <li key={i}>
          <Texts of={text} />
          {items && (
            <div className="mt-2">
              <Items of={items} />
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

function Part({ of }: { of: Block }) {
  if ("heading" in of) return <h3 className="mt-2 font-semibold">{of.heading}</h3>;
  if ("list" in of) return <Items of={of.list} />;
  return (
    <p>
      <Texts of={of.text} />
    </p>
  );
}

// NewIn is what the running version changed (docs/design.md, About), from the changelog; nothing if the page has no notes of it. The
// texts are data that React writes as text: nothing in them is HTML (ADR-0020).
export function NewIn() {
  const [notes] = useState(() => readReleaseNotes());
  if (!notes) return null;
  return (
    <Card title={`New in ${notes.version}`} headingId="about-new" geometry="about-new">
      <div className="flex flex-col gap-3 text-sm wrap-anywhere">
        {notes.blocks.map((block, i) => (
          <Part key={i} of={block} />
        ))}
      </div>
    </Card>
  );
}
