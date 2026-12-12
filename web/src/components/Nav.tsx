import { NavLink } from "react-router";

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `rounded px-2 py-1 text-sm hover:text-accent ${isActive ? "text-fg font-semibold underline decoration-accent decoration-2 underline-offset-4" : "text-muted"}`;

export function Nav() {
  return (
    <ul className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <li>
        <NavLink to="/" end className={linkClass}>
          Overview
        </NavLink>
      </li>
      <li>
        <NavLink to="/import" className={linkClass}>
          Import
        </NavLink>
      </li>
      <li>
        <NavLink to="/settings" className={linkClass}>
          Settings
        </NavLink>
      </li>
    </ul>
  );
}
