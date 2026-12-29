import { useState } from "react";

import { useIsAdmin } from "../../api/session";
import { useSetupStatus } from "../../api/setup";
import { ErrorView } from "../../components/ViewState";
import { RequireAdmin } from "../auth/RequireAdmin";
import { FirstPasswordPage } from "./FirstPasswordPage";
import { SetupPage } from "./SetupPage";

// SetupRoute is /setup: the admin's password first, for whoever has the code, then the account, for the admin.
export function SetupRoute() {
  const status = useSetupStatus();
  const admin = useIsAdmin();
  const [cameFromPassword, setCameFromPassword] = useState(false);

  if (status.data?.passwordNeeded) {
    if (!cameFromPassword) setCameFromPassword(true);
    return <FirstPasswordPage secureCookies={status.data.secureCookies} />;
  }
  if (status.isPending && !admin) {
    return (
      <p role="status" className="text-muted">
        Checking the setup…
      </p>
    );
  }
  // A visitor who may be needed for the first password: the sign-in would refuse everything.
  if (status.isError && !status.data && !admin)
    return <ErrorView error={status.error} onRetry={() => void status.refetch()} />;
  return (
    <RequireAdmin>
      <SetupPage focusFirst={cameFromPassword} />
    </RequireAdmin>
  );
}
