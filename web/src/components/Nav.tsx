import { useRef, type ComponentType } from "react";
import { Link, useLocation } from "react-router";

import type { Schemas } from "../api/client";
import { useViewer } from "../api/viewer";
import { follow, useShortcut } from "../shortcuts/actions";
import type { ShortcutId } from "../shortcuts/registry";
import { BarsIcon, InfoIcon, RewindIcon, SlidersIcon } from "./icons";

interface Item {
  to: string;
  label: string;
  Icon: ComponentType<{ size?: number }>;
  shortcut: ShortcutId;
  current: (path: string) => boolean;
  // utility items sit at the bottom of the rail (docs/design.md); the others form the primary group, centred.
  utility?: boolean;
  // shown: which viewers have it; every one, also while the viewer isn't known, without it.
  shown?: (viewer: Schemas["Viewer"] | undefined) => boolean;
}

// The main navigation (docs/design.md): at most five items, the same on the rail and the phone's bottom bar. Every viewer
// has Home, Settings and About; Rewind shows to those who may open a kind of it. Signing in and out and the import live in Settings,
// so Settings is also the current item on pages under it.
const items: Item[] = [
  {
    to: "/",
    label: "Home",
    Icon: BarsIcon,
    shortcut: "page.overview",
    current: (path) => path === "/",
  },
  {
    to: "/rewind",
    label: "Rewind",
    Icon: RewindIcon,
    shortcut: "page.rewind",
    current: (path) => path === "/rewind" || path.startsWith("/rewind/"),
    shown: (viewer) => (viewer?.rewind.length ?? 0) > 0,
  },
  {
    to: "/settings",
    label: "Settings",
    Icon: SlidersIcon,
    shortcut: "page.settings",
    current: (path) => path.startsWith("/settings") || path.startsWith("/import"),
    utility: true,
  },
  {
    to: "/about",
    label: "About",
    Icon: InfoIcon,
    shortcut: "page.about",
    current: (path) => path === "/about" || path.startsWith("/about/"),
    utility: true,
  },
];

// NavItem is one place of the navigation, with its letter (ADR-0036), which does what a click on it does.
function NavItem({ to, label, Icon, shortcut, active }: Item & { active: boolean }) {
  const link = useRef<HTMLAnchorElement>(null);
  useShortcut(shortcut, () => {
    follow(link.current);
  });
  return (
    <Link
      ref={link}
      to={to}
      aria-current={active ? "page" : undefined}
      className="group text-muted hover:text-fg aria-[current=page]:text-accent md:hover:bg-surface-2 md:aria-[current=page]:bg-accent-soft relative flex flex-1 flex-col items-center justify-center gap-1 rounded-md md:size-10 md:flex-none"
    >
      <span
        aria-hidden="true"
        className="bg-accent absolute top-0 left-1/2 hidden h-[0.1875rem] w-8 -translate-x-1/2 rounded-b-sm group-aria-[current=page]:block md:top-1/2 md:-left-3 md:h-6 md:w-[0.1875rem] md:translate-x-0 md:-translate-y-1/2 md:rounded-l-none md:rounded-r-sm"
      />
      <Icon size={20} />
      <span className="text-[0.6875rem] leading-none font-medium md:pointer-events-none md:absolute md:top-1/2 md:left-full md:z-40 md:ml-3 md:-translate-y-1/2 md:rounded-md md:bg-fg md:px-2 md:py-1 md:text-xs md:whitespace-nowrap md:text-bg md:opacity-0 md:shadow-float md:transition-opacity md:group-hover:opacity-100 md:group-focus-visible:opacity-100">
        {label}
      </span>
    </Link>
  );
}

export function Nav() {
  const { pathname } = useLocation();
  const viewer = useViewer().data;
  const visible = items.filter(({ shown }) => shown?.(viewer) ?? true);
  return (
    <ul className="flex h-14 md:h-full md:flex-col md:items-center md:gap-2 md:py-3">
      {visible.map((item, i) => {
        const { to, utility } = item;
        // On the rail the first primary item and the utility group each take the free space above them: the primary
        // group ends up centred and the utility group at the bottom.
        const push = i === 0 || (utility && !visible[i - 1]?.utility) ? "md:mt-auto" : "";
        return (
          <li key={to} className={`flex flex-1 md:flex-none ${push}`}>
            <NavItem {...item} active={item.current(pathname)} />
          </li>
        );
      })}
    </ul>
  );
}
