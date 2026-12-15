import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { useSession } from "../../api/session";
import { useSetupStatus } from "../../api/setup";

// Settings stays open, every page of it: signing out lives only there (docs/design.md), and an admin must always be
// able to sign out.
const OPEN = new Set(["/setup", "/login", "/settings"]);
const open = (path: string) => OPEN.has(path) || path.startsWith("/settings/");

// SetupGate sends the admin to /setup until first-run setup is done (ADR-0015), except from the pages above; guests
// see the app as it is.
export function SetupGate({ children }: { children: ReactNode }) {
  const session = useSession();
  const admin = session.data?.role === "admin";
  const setup = useSetupStatus(admin);
  const { pathname } = useLocation();
  if (admin && setup.data?.complete === false && !open(pathname))
    return <Navigate to="/setup" replace />;
  return <>{children}</>;
}
