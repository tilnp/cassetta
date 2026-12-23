import type { ReactNode } from "react";
import { Navigate, useLocation } from "react-router";

import { useSession } from "../../api/session";
import { ErrorView } from "../../components/ViewState";

// RequireAdmin shows an admin page only to the admin and sends anyone else to sign in, back here afterwards. The
// server enforces it anyway (ADR-0015): this only spares a guest a page of 401s.
export function RequireAdmin({ children }: { children: ReactNode }) {
  const session = useSession();
  const { pathname, search } = useLocation();
  if (session.isPending) {
    return (
      <p role="status" className="text-muted">
        Checking your session…
      </p>
    );
  }
  // Only without an answer yet: a failed background check keeps the page and what was typed into it.
  if (session.isLoadingError)
    return <ErrorView error={session.error} onRetry={() => void session.refetch()} />;
  if (session.data.role !== "admin") {
    return <Navigate to={`/login?next=${encodeURIComponent(pathname + search)}`} replace />;
  }
  return <>{children}</>;
}
