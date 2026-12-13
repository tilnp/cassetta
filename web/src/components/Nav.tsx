import { Link, useLocation } from "react-router";

// The main navigation (docs/design.md): at most five items, the same for every viewer in iteration 1. Signing in
// and out and the import live in Settings, so Settings is also the current item on pages under it.
const items = [
  { to: "/", label: "Home", current: (path: string) => path === "/" },
  {
    to: "/settings",
    label: "Settings",
    current: (path: string) => path.startsWith("/settings") || path.startsWith("/import"),
  },
] as const;

export function Nav() {
  const { pathname } = useLocation();
  return (
    <ul className="flex flex-wrap items-center gap-x-2 gap-y-1">
      {items.map(({ to, label, current }) => {
        const active = current(pathname);
        return (
          <li key={to}>
            <Link
              to={to}
              aria-current={active ? "page" : undefined}
              className={`hover:text-accent rounded px-2 py-1 text-sm ${active ? "text-fg decoration-accent font-semibold underline decoration-2 underline-offset-4" : "text-muted"}`}
            >
              {label}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
