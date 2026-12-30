import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { useSession } from "../../api/session";
import { useSetupStatus } from "../../api/setup";

// Settings stays open, every page of it: signing out lives only there (docs/design.md), and an admin must always be
// able to sign out. About too, with the version to name in a bug report.
const OPEN = new Set(["/setup", "/login", "/settings", "/about"]);
const open = (path: string) => OPEN.has(path) || /^\/(settings|about)\//.test(path);

// SetupGate leads everyone through the first-run setup until it is done (ADR-0015): to /setup from every page while no password is set, and
// after that, from all but the pages above, the admin to /setup and a guest to the sign-in, which goes on there.
export function SetupGate({ children }: { children: ReactNode }) {
  const role = useSession().data?.role;
  const setup = useSetupStatus().data;
  const { pathname } = useLocation();
  if (setup?.passwordNeeded && pathname !== "/setup") return <Navigate to="/setup" replace />;
  if (setup && !setup.complete && !setup.passwordNeeded && role && !open(pathname))
    return <Navigate to={role === "admin" ? "/setup" : "/login"} replace />;
  return <>{children}</>;
}
