// The part of CHANGELOG.md that the About page shows (docs/design.md, About). Vite reads it when it builds the app
// (vite.config.ts), so this file is in no bundle but for its types: the browser gets the data, never Markdown or HTML.

export type Inline =
  string | { code: string } | { strong: Inline[] } | { label: Inline[]; href: string };

export interface Item {
  text: Inline[];
  items?: Item[];
}

export type Block = { heading: string } | { text: Inline[] } | { list: Item[] };

const REPOSITORY = "https://github.com/tilnp/cassetta";

// releaseNotes is what a version changed, or null if there is nothing to say: a development build, or no such section.
// "Before you upgrade" is left out: it is for whoever runs the server, and guests read this too.
export function releaseNotes(changelog: string, version: string): Block[] | null {
  const lines = changelog.split(/\r?\n/);
  const section = sectionOf(lines, version);
  if (!section) return null;
  const blocks = read(withoutUpgrade(section), `${REPOSITORY}/blob/v${version}/`);
  return blocks.some((b) => !("heading" in b)) ? blocks : null;
}

// sectionOf picks the lines as scripts/release.sh does for the release's notes: the version's own section; for a release
// candidate without one, what isn't released.
function sectionOf(lines: string[], version: string): string[] | null {
  const [, release, rc] = /^(\d+\.\d+\.\d+)(-rc\.\d+)?$/.exec(version) ?? [];
  if (release === undefined) return null;
  const headed = (name: string) => lines.findIndex((l) => l.startsWith(`## [${name}]`));
  let at = headed(release);
  if (at < 0 && rc !== undefined) at = headed("Unreleased");
  if (at < 0) return null;
  const rest = lines.slice(at + 1);
  const end = rest.findIndex((l) => l.startsWith("## ") || /^\[[^\]]+\]: /.test(l));
  return end < 0 ? rest : rest.slice(0, end);
}

// withoutUpgrade drops the lines from the paragraph "**Before you upgrade …**" to the next heading. A section that still says it
// after that is written in a way this doesn't know, and guests would read the rest.
function withoutUpgrade(lines: string[]): string[] {
  const from = lines.findIndex(
    (l, i) => l.startsWith("**Before you upgrade") && !lines[i - 1]?.trim(),
  );
  const length = from < 0 ? 0 : lines.slice(from).findIndex((l) => l.startsWith("### "));
  const kept = lines.toSpliced(Math.max(from, 0), length < 0 ? lines.length : length);
  const text = kept.join(" ").replaceAll(/\s+/g, " ");
  if (/before you upgrade/i.test(text)) refuse("Before you upgrade");
  return kept;
}

// What Markdown has and the page can't show: a line that starts like this, and what is left in a text once inlines has read it. A wrong text
// would be worse than a build that stops, and changelog.test.ts reads every section first.
const UNKNOWN_LINE = /^(\s|#|>|\||[-*+](\s|$)|-+$|=+$|:?-+:?\s*\||1[.)](\s|$)|```)|!\[/;
const UNKNOWN_REST = /[*`~\\]|\]\s?[[(]|(^|[^\p{L}\p{N}_])_/u;

function refuse(text: string): never {
  throw new Error(`CHANGELOG.md: the About page can't show ${JSON.stringify(text)}`);
}

// read turns a section into blocks: "### " headings, paragraphs, and lists of "- " items, two spaces deeper per level. A line that
// isn't one of these goes on with the text before it.
function read(lines: string[], files: string): Block[] {
  const blocks: Block[] = [];
  // Texts are joined first and read at the end: bold or a link may go over a line's end.
  const pending: { raw: string; into: Inline[] }[] = [];
  let open = false; // whether the next line may go on with the last text
  let levels: Item[][] = []; // the lists that are open, from the outermost one
  const text = (raw: string) => {
    if (UNKNOWN_LINE.test(raw) || /^\d+[.)] /.test(raw)) refuse(raw);
    const into: Inline[] = [];
    pending.push({ raw, into });
    return into;
  };
  for (const line of lines) {
    const last = pending.at(-1);
    const item = /^((?: {2})*)- (.+)$/.exec(line);
    const heading = /^### (.+)$/.exec(line);
    if (!line.trim()) {
      open = false; // but a list goes on: blank lines between its items don't end it
    } else if (heading?.[1] !== undefined) {
      const [name, ...more] = inlines(heading[1].trim(), files);
      if (typeof name !== "string" || more.length > 0) refuse(line);
      blocks.push({ heading: name });
      open = false;
      levels = [];
    } else if (item) {
      const depth = (item[1] ?? "").length / 2;
      const next: Item = { text: text((item[2] ?? "").trim()) };
      if (depth === 0 && levels.length === 0) {
        const list: Item[] = [];
        blocks.push({ list });
        levels = [list];
      } else if (depth === levels.length) {
        const parent = levels[depth - 1]?.at(-1);
        if (parent) levels.push((parent.items = []));
      }
      const list = levels[depth];
      if (!list) refuse(line);
      list.push(next);
      levels.length = depth + 1;
      open = true;
    } else if (open && last) {
      const more = line.trim();
      if (UNKNOWN_LINE.test(more)) refuse(line);
      last.raw += ` ${more}`;
    } else {
      blocks.push({ text: text(line) });
      open = true;
      levels = [];
    }
  }
  for (const { raw, into } of pending) into.push(...inlines(raw, files));
  return blocks;
}

const INLINE = /`([^`]+)`|\*\*((?:`[^`]*`|[^`*])+)\*\*|\[((?:`[^`]*`|[^`\]])+)\]\(([^()\s]+)\)/g;

// inlines reads code, bold text and links; HTML is text.
function inlines(raw: string, files: string): Inline[] {
  // What stands around them, as one text: an unknown pair may have one of them between its ends.
  const around = raw.replace(INLINE, "x");
  if (UNKNOWN_REST.test(around)) refuse(raw);
  const out: Inline[] = [];
  const add = (...parts: Inline[]) => {
    for (const part of parts) {
      const last = out.at(-1);
      if (typeof part === "string" && typeof last === "string") out[out.length - 1] = last + part;
      else if (part !== "") out.push(part);
    }
  };
  let done = 0;
  for (const m of raw.matchAll(INLINE)) {
    add(raw.slice(done, m.index));
    done = m.index + m[0].length;
    const [, code, bold, link, target = ""] = m;
    if (code !== undefined) add({ code });
    else if (bold !== undefined) add({ strong: inlines(bold, files) });
    else if (link !== undefined) {
      const href = address(target, files);
      if (href) add({ label: inlines(link, files), href });
      else add(...inlines(link, files));
    }
  }
  add(raw.slice(done));
  return out;
}

// address is where a link goes: a file of the repository, as it was at this version, or an https address; null for any other.
function address(target: string, files: string): string | null {
  if (/^https:\/\/[^/]/.test(target)) return target;
  return /^[^:#/\\][^:\\]*$/.test(target) ? files + target : null;
}
