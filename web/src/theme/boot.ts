import { applyLook } from "./apply";
import { storedLook } from "./stored";

// The page's first script (ADR-0035): it draws the page with the theme this browser has stored before the browser paints anything. It is a file of its own,
// built by the plugin in vite.config.ts as a classic script, which the browser waits for, unlike the app's module. Without it, or if it fails, the app
// does the same a moment later (src/main.tsx).
try {
  applyLook(storedLook());
} catch {
  // Nothing may keep the page from opening.
}
