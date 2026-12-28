import { Navigate, Outlet, Route, Routes, useLocation } from "react-router";

import { useFollowRestore } from "./api/backup";
import { useFollowTabs } from "./api/session";
import { useViewer } from "./api/viewer";
import { AppShell } from "./components/AppShell";
import { Nav } from "./components/Nav";
import { LoginPage } from "./features/auth/LoginPage";
import { RequireAdmin } from "./features/auth/RequireAdmin";
import { NotFoundPage } from "./features/errors/NotFoundPage";
import { HomePage } from "./features/home/HomePage";
import { RewindLanding, RewindPage } from "./features/rewind/RewindPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { SetupGate } from "./features/setup/SetupGate";
import { SetupPage } from "./features/setup/SetupPage";

// The import is Settings › Data (owner, PR #11; its own page since 2026-12-15); /import stays as an alias, keeping its
// ?job=.
function ImportRedirect() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: "/settings/data", search }} replace />;
}

function Layout() {
  useFollowTabs();
  useViewer(); // asked with the session at startup, so the pages that need it rarely wait (docs/design.md)
  useFollowRestore();
  return (
    <AppShell nav={<Nav />}>
      <SetupGate>
        <Outlet />
      </SetupGate>
    </AppShell>
  );
}

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<HomePage />} />
        <Route path="rewind" element={<RewindLanding />} />
        <Route path="rewind/:period" element={<RewindPage />} />
        <Route path="login" element={<LoginPage />} />
        <Route
          path="setup"
          element={
            <RequireAdmin>
              <SetupPage />
            </RequireAdmin>
          }
        />
        <Route
          path="import"
          element={
            <RequireAdmin>
              <ImportRedirect />
            </RequireAdmin>
          }
        />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="settings/:section" element={<SettingsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
