import { devices } from "@playwright/test";

const presets = new Map([
  ["chromium", "Desktop Chrome"],
  ["firefox", "Desktop Firefox"],
  ["webkit", "Desktop Safari"],
]);

// e2eBrowser gives the browser the whole suite runs in, and Playwright's desktop preset for it: E2E_BROWSER, Chromium
// when it is unset or empty. Any other value throws: a typo must not run the suite in another browser than asked for.
export function e2eBrowser(env: NodeJS.ProcessEnv) {
  const name = env["E2E_BROWSER"] || "chromium";
  const preset = presets.get(name);
  if (!preset) {
    throw new Error(
      `E2E_BROWSER is ${JSON.stringify(name)}, but must be chromium, firefox or webkit`,
    );
  }
  return { name, device: devices[preset] };
}
