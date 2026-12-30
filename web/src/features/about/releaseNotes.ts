import { readBootstrap } from "../../bootstrap";
import type { Block } from "./changelog";

export interface ReleaseNotes {
  version: string;
  blocks: Block[];
}

// readReleaseNotes is what the build wrote into the page (vite.config.ts): the changelog's section of the version it was built for.
// null without one, as in a development build, and if the server says that it is another version.
export function readReleaseNotes(doc: Document = document): ReleaseNotes | null {
  const text = doc.getElementById("cassetta-release-notes")?.textContent;
  if (!text) return null;
  try {
    const { version, blocks } = JSON.parse(text) as Partial<ReleaseNotes>;
    if (version !== readBootstrap(doc).version || !blocks?.length) return null;
    return { version, blocks };
  } catch {
    return null; // a broken element is no reason not to show the rest of the page
  }
}
