import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { useSession } from "../../api/session";
import { useSetupStatus } from "../../api/setup";

const OPEN = new Set(["/setup", "/login"]);

// SetupGate sends the admin to /setup until first-run setup is done (ADR-0015); guests see the app as it is.
export function SetupGate({ children }: { children: ReactNode }) {
  const session = useSession();
  const admin = session.data?.role === "admin";
  const setup = useSetupStatus(admin);
  const { pathname } = useLocation();
  if (admin && setup.data?.complete === false && !OPEN.has(pathname))
    return <Navigate to="/setup" replace />;
  return <>{children}</>;
}
