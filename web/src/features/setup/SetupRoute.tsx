import { useState } from "react";

import { useIsAdmin } from "../../api/session";
import { useSetupStatus, useUnanswered } from "../../api/setup";
import { ErrorView } from "../../components/ViewState";
import { RequireAdmin } from "../auth/RequireAdmin";
import { FirstPasswordPage } from "./FirstPasswordPage";
import { SetupPage } from "./SetupPage";

// SetupRoute is /setup: the admin's password first, for whoever has the code, then the account, for the admin. No keyboard shortcut works there:
// it would lose what is typed, and most pages only lead back here.
export function SetupRoute() {
  const status = useSetupStatus();
  const unanswered = useUnanswered(status);
  const admin = useIsAdmin();
  const [cameFromPassword, setCameFromPassword] = useState(false);

  if (status.data?.passwordNeeded) {
    if (!cameFromPassword) setCameFromPassword(true);
    return (
      <div data-no-shortcuts className="contents">
        <FirstPasswordPage secureCookies={status.data.secureCookies} />
      </div>
    );
  }
  // Without the status a visitor may be the one who has to set the password, and the sign-in would refuse everything.
  if (unanswered && !admin)
    return <ErrorView error={unanswered} onRetry={() => void status.refetch()} />;
  if (status.isPending && !admin) {
    return (
      <p role="status" className="text-muted">
        Checking the setup…
      </p>
    );
  }
  return (
    <RequireAdmin>
      <div data-no-shortcuts className="contents">
        <SetupPage focusFirst={cameFromPassword} />
      </div>
    </RequireAdmin>
  );
}
