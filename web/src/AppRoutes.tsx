import { Navigate, Outlet, Route, Routes, useLocation } from "react-router";

import { useViewer } from "./api/viewer";
import { readBootstrap } from "./bootstrap";
import { AppShell } from "./components/AppShell";
import { Nav } from "./components/Nav";
import { LoginPage } from "./features/auth/LoginPage";
import { RequireAdmin } from "./features/auth/RequireAdmin";
import { NotFoundPage } from "./features/errors/NotFoundPage";
import { HomePage } from "./features/home/HomePage";
import { TopPage } from "./features/home/TopPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { SetupGate } from "./features/setup/SetupGate";
import { SetupPage } from "./features/setup/SetupPage";

// The import is Settings › Data (owner, PR #11); /import stays as an alias, keeping its ?job=.
function ImportRedirect() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: "/settings", search, hash: "#data" }} replace />;
}

function Layout() {
  useViewer(); // asked with the session at startup, so the pages that need it rarely wait (docs/design.md)
  return (
    <AppShell nav={<Nav />} version={readBootstrap().version}>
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
        <Route path="top/:kind" element={<TopPage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
