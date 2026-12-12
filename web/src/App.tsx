import { readBootstrap } from "./bootstrap";
import { AppShell } from "./components/AppShell";

export function App() {
  return (
    <AppShell nav={null} version={readBootstrap().version}>
      <h1 className="text-2xl font-semibold">Cassetta</h1>
    </AppShell>
  );
}
