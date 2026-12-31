import { useRef, type ReactNode } from "react";
import { Link } from "react-router";

import { CassetteIcon } from "./icons";

interface Props {
  nav: ReactNode;
  children?: ReactNode;
}

// The page frame (docs/design.md, ADR-0005 landmarks): a skip link; the header (banner) holding the brand mark; the
// main navigation, a 64 px rail at the left from 768 px up and a bottom bar on phones; the main content. No footer: the
// version is on the About page. The header sits at the top of the rail on wide screens and is a top bar on phones.
export function AppShell({ nav, children }: Props) {
  const main = useRef<HTMLElement>(null);
  return (
    <div className="flex min-h-screen flex-col pb-[calc(3.5rem+env(safe-area-inset-bottom))] md:pb-0 md:pl-16">
      <a
        href="#main"
        onClick={(e) => {
          e.preventDefault(); // the browser's jump would add an entry to the history that the router doesn't know (ADR-0005)
          main.current?.scrollIntoView();
          main.current?.focus({ preventScroll: true });
        }}
        className="bg-accent text-accent-fg sr-only rounded-md px-3 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50"
      >
        Skip to content
      </a>
      <header className="border-border bg-surface flex h-12 items-center border-b px-4 md:fixed md:top-0 md:left-0 md:z-30 md:h-16 md:w-16 md:justify-center md:border-r md:border-b-0 md:px-0">
        <Link
          to="/"
          className="text-fg flex items-center gap-2 rounded-md p-1 font-semibold tracking-tight"
        >
          <CassetteIcon size={28} className="text-accent" />
          <span className="md:sr-only">Cassetta</span>
        </Link>
      </header>
      <nav
        aria-label="Main"
        className="border-border bg-surface fixed right-(--page-gap) bottom-0 left-0 z-30 border-t pb-[env(safe-area-inset-bottom)] md:top-16 md:right-auto md:left-0 md:w-16 md:border-t-0 md:border-r md:pb-0"
      >
        {nav}
      </nav>
      <main
        ref={main}
        id="main"
        tabIndex={-1}
        className="mx-auto w-full max-w-content flex-1 px-4 py-6 outline-none md:px-6 md:py-8 lg:px-8"
      >
        {children}
      </main>
    </div>
  );
}
