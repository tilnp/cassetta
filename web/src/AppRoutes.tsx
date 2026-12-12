import { Outlet, Route, Routes } from "react-router";

import { readBootstrap } from "./bootstrap";
import { AppShell } from "./components/AppShell";
import { Nav } from "./components/Nav";
import { LoginPage } from "./features/auth/LoginPage";
import { NotFoundPage } from "./features/errors/NotFoundPage";
import { HomePage } from "./features/home/HomePage";
import { ImportPage } from "./features/import/ImportPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { SetupPage } from "./features/setup/SetupPage";

function Layout() {
  return (
    <AppShell nav={<Nav />} version={readBootstrap().version}>
      <Outlet />
    </AppShell>
  );
}

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<HomePage />} />
        <Route path="login" element={<LoginPage />} />
        <Route path="setup" element={<SetupPage />} />
        <Route path="import" element={<ImportPage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
