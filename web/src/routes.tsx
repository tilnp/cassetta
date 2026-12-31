import type { ReactNode } from "react";
import type { RouteObject } from "react-router";

import { AppRoutes } from "./AppRoutes";
import { CrashPage } from "./features/errors/CrashPage";

// routes are the data router's (ADR-0005): one, with the app's own in it. It is a data router only so that a navigation can be held back; the server's state is
// TanStack Query's, so there are no loaders or actions. ui is for tests.
export const routes = (ui: ReactNode = <AppRoutes />): RouteObject[] => [
  { path: "*", element: ui, errorElement: <CrashPage /> },
];
