import type { ReactNode } from "react";

interface Props {
  nav: ReactNode;
  version: string;
  children?: ReactNode;
}

// The page frame: skip link, header with the main navigation, the main content and a footer (ADR-0005 landmarks).
export function AppShell({ nav, version, children }: Props) {
  return (
    <div className="flex min-h-screen flex-col">
      <a
        href="#main"
        className="bg-accent text-accent-fg sr-only rounded px-3 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50"
      >
        Skip to content
      </a>
      <header className="border-border bg-surface border-b">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
          <span className="text-lg font-semibold tracking-tight">Cassetta</span>
          <nav aria-label="Main" className="flex flex-1 flex-wrap items-center gap-x-4 gap-y-2">
            {nav}
          </nav>
        </div>
      </header>
      <main
        id="main"
        tabIndex={-1}
        className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 outline-none"
      >
        {children}
      </main>
      <footer className="border-border text-muted border-t">
        <div className="mx-auto max-w-6xl px-4 py-3 text-sm">Cassetta {version}</div>
      </footer>
    </div>
  );
}
