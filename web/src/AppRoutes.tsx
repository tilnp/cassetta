import { Outlet, Route, Routes } from "react-router";

import { readBootstrap } from "./bootstrap";
import { AppShell } from "./components/AppShell";
import { Nav } from "./components/Nav";
import { LoginPage } from "./features/auth/LoginPage";
import { RequireAdmin } from "./features/auth/RequireAdmin";
import { NotFoundPage } from "./features/errors/NotFoundPage";
import { HomePage } from "./features/home/HomePage";
import { ImportPage } from "./features/import/ImportPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { SetupGate } from "./features/setup/SetupGate";
import { SetupPage } from "./features/setup/SetupPage";

function Layout() {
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
              <ImportPage />
            </RequireAdmin>
          }
        />
        <Route
          path="settings"
          element={
            <RequireAdmin>
              <SettingsPage />
            </RequireAdmin>
          }
        />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
