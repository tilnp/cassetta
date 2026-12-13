import { Link, NavLink, useNavigate } from "react-router";

import { genericFailure } from "../api/messages";
import { useLogout, useSession } from "../api/session";
import { Skeleton } from "./ui";

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `rounded px-2 py-1 text-sm hover:text-accent ${isActive ? "text-fg font-semibold underline decoration-accent decoration-2 underline-offset-4" : "text-muted"}`;

// A failed sign-out must say so: the admin may walk away from a shared computer believing it worked (review finding 3).
function signOutFailure(error: unknown): string {
  const text = genericFailure(error);
  return `Couldn't sign out: ${text.charAt(0).toLowerCase()}${text.slice(1)}`;
}

export function Nav() {
  const session = useSession();
  const logout = useLogout();
  const navigate = useNavigate();
  const admin = session.data?.role === "admin";
  return (
    <div className="flex flex-1 flex-wrap items-center justify-between gap-2">
      <ul className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <li>
          <NavLink to="/" end className={linkClass}>
            Overview
          </NavLink>
        </li>
        {admin && (
          <>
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
          </>
        )}
      </ul>
      <div className="flex flex-wrap items-center justify-end gap-2">
        {logout.isError && (
          <p role="alert" className="text-danger text-sm">
            {signOutFailure(logout.error)}
          </p>
        )}
        {session.isPending ? (
          <Skeleton className="h-7 w-16" />
        ) : admin ? (
          <button
            type="button"
            className="text-muted hover:text-accent rounded px-2 py-1 text-sm"
            disabled={logout.isPending}
            onClick={() => {
              logout.mutate(undefined, {
                onSuccess: () => {
                  void navigate("/");
                },
              });
            }}
          >
            Sign out
          </button>
        ) : (
          <Link to="/login" className="text-muted hover:text-accent rounded px-2 py-1 text-sm">
            Sign in
          </Link>
        )}
      </div>
    </div>
  );
}
